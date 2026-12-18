//go:build !(js && wasm)

package simcore

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// ErrUnavailable means no simcore binary could be started.
var ErrUnavailable = errors.New("simcore unavailable")

// Client is a persistent JSON-RPC 2.0 stdio session with simcore-cli.
type Client struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	mu     sync.Mutex
	nextID atomic.Int64
	timeout time.Duration
	closed atomic.Bool
}

// LookPath finds a simcore binary. Order: SIMCORE_BIN, ./bin/simcore,
// third_party/simcore/target/release/simcore, then PATH.
func LookPath() string {
	if p := os.Getenv("SIMCORE_BIN"); p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	candidates := []string{
		"bin/simcore",
		filepath.Join("third_party", "simcore", "target", "release", "simcore"),
	}
	if wd, err := os.Getwd(); err == nil {
		for _, rel := range candidates {
			p := filepath.Join(wd, rel)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
		// Walk up a few parents so tests under package dirs still find ./bin/simcore.
		dir := wd
		for i := 0; i < 6; i++ {
			for _, rel := range candidates {
				p := filepath.Join(dir, rel)
				if st, err := os.Stat(p); err == nil && !st.IsDir() {
					return p
				}
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if p, err := exec.LookPath("simcore"); err == nil {
		return p
	}
	return ""
}

// Available reports whether a simcore binary is present on this machine.
func Available() bool { return LookPath() != "" }

// Start launches `simcore stdio`. bin may be empty to use LookPath().
func Start(bin string, timeout time.Duration) (*Client, error) {
	if bin == "" {
		bin = LookPath()
	}
	if bin == "" {
		return nil, ErrUnavailable
	}
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	cmd := exec.Command(bin, "stdio")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("start simcore: %w", err)
	}
	c := &Client{
		cmd:     cmd,
		stdin:   stdin,
		stdout:  bufio.NewReader(stdout),
		timeout: timeout,
	}
	if _, err := c.Version(); err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("simcore handshake: %w", err)
	}
	return c, nil
}

// Close shuts the JSON-RPC session down and waits for the process to exit.
func (c *Client) Close() error {
	if c == nil || c.closed.Swap(true) {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_, _ = c.callLocked("shutdown", nil)
	_ = c.stdin.Close()
	done := make(chan error, 1)
	go func() { done <- c.cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second):
		_ = c.cmd.Process.Kill()
		return <-done
	}
}

// Version returns the simcore package version string.
func (c *Client) Version() (string, error) {
	raw, err := c.call("version", nil)
	if err != nil {
		return "", err
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", err
	}
	return v, nil
}

// Materials lists the built-in registry.
func (c *Client) Materials() ([]Card, error) {
	raw, err := c.call("materials", nil)
	if err != nil {
		return nil, err
	}
	var cards []Card
	if err := json.Unmarshal(raw, &cards); err != nil {
		return nil, err
	}
	return cards, nil
}

// Material fetches one card by simcore registry id.
func (c *Client) Material(id string) (Card, error) {
	raw, err := c.call("material", map[string]any{"id": id})
	if err != nil {
		return Card{}, err
	}
	var card Card
	if err := json.Unmarshal(raw, &card); err != nil {
		return Card{}, err
	}
	return card, nil
}

// Clearance runs the BVH triangle-mesh clearance query (units: mm).
func (c *Client) Clearance(a, b Mesh) (ClearanceResult, error) {
	if len(a.Vertices) == 0 || len(a.Triangles) == 0 || len(b.Vertices) == 0 || len(b.Triangles) == 0 {
		return ClearanceResult{}, fmt.Errorf("clearance requires non-empty meshes")
	}
	raw, err := c.call("clearance", map[string]any{
		"vertices_a":  a.Vertices,
		"triangles_a": a.Triangles,
		"vertices_b":  b.Vertices,
		"triangles_b": b.Triangles,
	})
	if err != nil {
		return ClearanceResult{}, err
	}
	var hit ClearanceResult
	if err := json.Unmarshal(raw, &hit); err != nil {
		return ClearanceResult{}, err
	}
	return hit, nil
}

// RunStudy sends a study document to method "run".
func (c *Client) RunStudy(study map[string]any) (StudyResult, error) {
	raw, err := c.call("run", study)
	if err != nil {
		return StudyResult{}, err
	}
	var out StudyResult
	if err := json.Unmarshal(raw, &out); err != nil {
		return StudyResult{}, err
	}
	if out.Status == "error" {
		msg := "simcore study error"
		if len(out.Messages) > 0 {
			msg = out.Messages[0]
		}
		return out, fmt.Errorf("%s", msg)
	}
	return out, nil
}

// ToolDeflectionUM computes Cowper circular-cantilever tip deflection for a
// known transverse force on a tool shank. youngsMPa is the tool grade modulus
// (carbide ~600000, HSS ~210000), not the stock card.
func (c *Client) ToolDeflectionUM(forceN, stickoutMM, diameterMM, youngsMPa, nu float64) (float64, error) {
	if forceN <= 0 || stickoutMM <= 0 || diameterMM <= 0 || youngsMPa <= 0 {
		return 0, nil
	}
	if nu <= 0 || nu >= 0.5 {
		nu = 0.22
	}
	const (
		mc = 0.01
		fz = 0.1
	)
	// h = 1 mm → kc = kc1.1 regardless of mc, so Fc = forceN when b = h = 1.
	kt := forceN * math.Pow(fz, -mc)
	study := map[string]any{
		"schema_version": "1.0.0",
		"study_type":     "cnc_cutting",
		"material_id":    "tool_shank",
		"materials": []map[string]any{{
			"schema_version":        "1.0.0",
			"id":                    "tool_shank",
			"name":                  "Tool shank",
			"category":              "metal",
			"standard":              "millwright-tool",
			"density_g_cm3":         14.9,
			"youngs_modulus_mpa":    youngsMPa,
			"poissons_ratio":        nu,
			"yield_strength_mpa":    3000.0,
			"ultimate_strength_mpa": 3000.0,
			"source":                "Millwright transient tool-shank card for simcore cantilever",
			"cnc_cutting": map[string]any{
				"kc1_1_mpa": forceN, "mc": mc,
				"kt_c_mpa": kt, "kr_c_mpa": kt * 0.35, "ka_c_mpa": kt * 0.2,
				"kr_over_kt": 0.35, "ka_over_kt": 0.2,
				"vc_m_per_min": 100.0, "fz_mm": fz, "rake_deg": 0.0,
			},
		}},
		"operation":         "turning",
		"chip_width_mm":     1.0,
		"chip_thickness_mm": 1.0,
		"diameter_mm":       diameterMM,
		"stickout_mm":       stickoutMM,
		"kc1_1_mpa":         forceN,
		"mc":                mc,
		"vc_m_per_min":      100.0,
		"rake_deg":          0.0,
	}
	out, err := c.RunStudy(study)
	if err != nil {
		return 0, err
	}
	defl, _ := asFloat(out.Result["deflection_mm"])
	return defl * 1000, nil
}

// ThinWallDeflectionUM runs a small T4 cantilever FEA for a thin wall under a
// cutting load and returns the tip deflection in micrometres.
// materialID is a simcore registry id (for example al_6061_t6).
func (c *Client) ThinWallDeflectionUM(materialID string, forceN, lengthMM, widthMM, heightMM float64) (float64, error) {
	if materialID == "" || forceN <= 0 || lengthMM <= 0 || widthMM <= 0 || heightMM <= 0 {
		return 0, nil
	}
	study := map[string]any{
		"schema_version": "1.0.0",
		"study_type":     "static_structural",
		"material_id":    materialID,
		"solver":         "skyline_ldlt",
		"model": map[string]any{
			"kind":      "cantilever_rect",
			"length_mm": lengthMM,
			"width_mm":  widthMM,
			"height_mm": heightMM,
			"load_n":    forceN,
			"nx":        6,
			"ny":        1,
			"nz":        1,
			"element":   "t4",
		},
	}
	out, err := c.RunStudy(study)
	if err != nil {
		return 0, err
	}
	analytical, _ := out.Result["analytical"].(map[string]any)
	if analytical == nil {
		return 0, fmt.Errorf("thin-wall study missing analytical block")
	}
	if fea, ok := asFloat(analytical["fea_tip_deflection_mm"]); ok && fea > 0 {
		return fea * 1000, nil
	}
	timo, _ := asFloat(analytical["timoshenko_tip_deflection_mm"])
	return timo * 1000, nil
}

func (c *Client) call(method string, params any) (json.RawMessage, error) {
	if c == nil || c.closed.Load() {
		return nil, ErrUnavailable
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.callLocked(method, params)
}

func (c *Client) callLocked(method string, params any) (json.RawMessage, error) {
	id := c.nextID.Add(1)
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
	}
	if params != nil {
		payload["params"] = params
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if _, err := c.stdin.Write(append(raw, '\n')); err != nil {
		return nil, fmt.Errorf("simcore write: %w", err)
	}

	type readResult struct {
		line []byte
		err  error
	}
	ch := make(chan readResult, 1)
	go func() {
		line, err := c.stdout.ReadBytes('\n')
		ch <- readResult{line, err}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	var line []byte
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("simcore %s: timeout after %s", method, c.timeout)
	case rr := <-ch:
		if rr.err != nil {
			return nil, fmt.Errorf("simcore read: %w", rr.err)
		}
		line = rr.line
	}

	var resp struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(line, &resp); err != nil {
		return nil, fmt.Errorf("simcore decode: %w", err)
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("simcore %s: %s", method, resp.Error.Message)
	}
	return resp.Result, nil
}

func asFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}
