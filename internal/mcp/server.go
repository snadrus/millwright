// Package mcp serves Millwright over stdio as a Model Context Protocol server.
// Framing is Content-Length, matching the MCP stdio transport.
package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"cncsim/internal/geom"
	"cncsim/internal/model"
	"cncsim/internal/physics"
	"cncsim/internal/samples"
	"cncsim/internal/sim"
)

const (
	protocolVersion = "2024-11-05"
	maxMessage      = 8 << 20
)

// Serve reads JSON-RPC messages from r and writes responses to w until EOF.
func Serve(r io.Reader, w io.Writer) error {
	br := bufio.NewReader(r)
	for {
		msg, err := readMsg(br)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		resp := dispatch(msg)
		if resp == nil {
			continue
		}
		if err := writeMsg(w, resp); err != nil {
			return err
		}
	}
}

type rpcReq struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func dispatch(msg []byte) []byte {
	var req rpcReq
	if err := json.Unmarshal(msg, &req); err != nil {
		return must(errResp(nil, -32700, "parse error"))
	}
	if note(req.ID) {
		return nil
	}
	switch req.Method {
	case "initialize":
		return must(okResp(req.ID, map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities": map[string]any{
				"tools": map[string]any{"listChanged": false},
			},
			"serverInfo": map[string]any{"name": "millwright", "version": "0.1.0"},
		}))
	case "ping":
		return must(okResp(req.ID, map[string]any{}))
	case "tools/list":
		return must(okResp(req.ID, map[string]any{"tools": toolDefs()}))
	case "tools/call":
		return must(okResp(req.ID, callTool(req.Params)))
	default:
		return must(errResp(req.ID, -32601, "method not found"))
	}
}

func note(id json.RawMessage) bool {
	return len(id) == 0 || string(id) == "null"
}

func toolDefs() []map[string]any {
	obj := func(props map[string]any, required ...string) map[string]any {
		s := map[string]any{"type": "object", "properties": props}
		if len(required) > 0 {
			s["required"] = required
		}
		return s
	}
	return []map[string]any{
		{
			"name":        "list_samples",
			"description": "List the bundled CNC programs (aerospace bracket, crash demo, 3+2 manifold).",
			"inputSchema": obj(map[string]any{}),
		},
		{
			"name":        "get_sample",
			"description": "Return one bundled program, including its G-code, stock, tools, and fixtures.",
			"inputSchema": obj(map[string]any{
				"id": map[string]any{"type": "string", "description": "bracket, crash, or fiveaxis"},
			}, "id"),
		},
		{
			"name":        "list_materials",
			"description": "List stock alloys and their Altintas / Kienzle cutting coefficients.",
			"inputSchema": obj(map[string]any{}),
		},
		{
			"name":        "verify_gcode",
			"description": "Verify a G-code program. Returns collisions, overload, deflection, MRR, power, and cycle time. ok is false when any error-level finding is present. Pass sampleId to use a bundled setup, gcode to replace or supply the program, and material to override the alloy.",
			"inputSchema": obj(map[string]any{
				"sampleId": map[string]any{"type": "string"},
				"gcode":    map[string]any{"type": "string"},
				"material": map[string]any{"type": "string", "description": "6061-T6, 7075-T6, 1018, 4140, 304, or Ti-6Al-4V"},
				"frames":   map[string]any{"type": "integer", "minimum": 0, "maximum": 16, "description": "Stock mesh snapshots. Default 0."},
			}),
		},
	}
}

type toolResult struct {
	Content []contentBlock `json:"content"`
	IsError bool           `json:"isError,omitempty"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func callTool(params json.RawMessage) toolResult {
	var call struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if len(params) > 0 && string(params) != "null" {
		if err := json.Unmarshal(params, &call); err != nil {
			return toolErr(err.Error())
		}
	}
	switch call.Name {
	case "list_samples":
		type card struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Summary string `json:"summary"`
			Expect  string `json:"expect"`
		}
		out := make([]card, 0, 3)
		for _, s := range samples.All() {
			out = append(out, card{ID: s.ID, Name: s.Name, Summary: s.Summary, Expect: s.Expect})
		}
		return toolOK(out)
	case "get_sample":
		var a struct {
			ID string `json:"id"`
		}
		if err := unmarshalArgs(call.Arguments, &a); err != nil {
			return toolErr(err.Error())
		}
		s, ok := samples.Get(a.ID)
		if !ok {
			return toolErr(fmt.Sprintf("unknown sample %q", a.ID))
		}
		return toolOK(s)
	case "list_materials":
		return toolOK(physics.Library())
	case "verify_gcode":
		var a struct {
			SampleID string `json:"sampleId"`
			GCode    string `json:"gcode"`
			Material string `json:"material"`
			Frames   int    `json:"frames"`
		}
		if err := unmarshalArgs(call.Arguments, &a); err != nil {
			return toolErr(err.Error())
		}
		req, err := requestFrom(a.SampleID, a.GCode, a.Material, a.Frames)
		if err != nil {
			return toolErr(err.Error())
		}
		res, err := sim.Run(req)
		if err != nil {
			return toolErr(err.Error())
		}
		b, err := sim.MarshalResult(res, a.Frames > 0)
		if err != nil {
			return toolErr(err.Error())
		}
		return toolResult{Content: []contentBlock{{Type: "text", Text: string(b)}}}
	default:
		return toolErr("unknown tool " + call.Name)
	}
}

func requestFrom(sampleID, gcode, material string, frames int) (model.Request, error) {
	var req model.Request
	if sampleID != "" {
		s, ok := samples.Get(sampleID)
		if !ok {
			return req, fmt.Errorf("unknown sample %q", sampleID)
		}
		req = s.Request
	}
	if strings.TrimSpace(gcode) != "" {
		req.GCode = gcode
	}
	if strings.TrimSpace(req.GCode) == "" {
		return req, fmt.Errorf("provide sampleId or gcode")
	}
	if material != "" {
		req.Material = material
	}
	if req.Material == "" {
		req.Material = "6061-T6"
	}
	if req.Stock.Max.X <= req.Stock.Min.X || req.Stock.Max.Y <= req.Stock.Min.Y || req.Stock.Max.Z <= req.Stock.Min.Z {
		req.Stock = model.Box{Max: geom.Vec3{X: 100, Y: 80, Z: 25}}
	}
	if len(req.Tools) == 0 {
		req.Tools = []model.Tool{{
			Number: 1, Name: "10 mm flat", Kind: "flat", Diameter: 10, Flutes: 4,
			StickOut: 30, FluteLength: 22, Grade: "carbide",
		}}
	}
	req.Frames = frames
	return req, nil
}

func unmarshalArgs(raw json.RawMessage, dest any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return json.Unmarshal(raw, dest)
}

func toolOK(v any) toolResult {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return toolErr(err.Error())
	}
	return toolResult{Content: []contentBlock{{Type: "text", Text: string(b)}}}
}

func toolErr(msg string) toolResult {
	return toolResult{
		IsError: true,
		Content: []contentBlock{{Type: "text", Text: msg}},
	}
}

func okResp(id json.RawMessage, result any) ([]byte, error) {
	return json.Marshal(struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Result  any             `json:"result"`
	}{"2.0", id, result})
}

func errResp(id json.RawMessage, code int, msg string) ([]byte, error) {
	if len(id) == 0 {
		id = []byte("null")
	}
	return json.Marshal(struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Error   rpcErr          `json:"error"`
	}{"2.0", id, rpcErr{Code: code, Message: msg}})
}

func must(b []byte, err error) []byte {
	if err != nil {
		b, _ = errResp(nil, -32603, err.Error())
	}
	return b
}

func readMsg(r *bufio.Reader) ([]byte, error) {
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			if err == io.EOF && strings.TrimSpace(line) == "" && length < 0 {
				return nil, io.EOF
			}
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if strings.HasPrefix(strings.ToLower(line), "content-length:") {
			parts := strings.SplitN(line, ":", 2)
			var n int
			if len(parts) != 2 {
				return nil, fmt.Errorf("bad content-length")
			}
			if _, err := fmt.Sscanf(strings.TrimSpace(parts[1]), "%d", &n); err != nil {
				return nil, fmt.Errorf("bad content-length")
			}
			length = n
		}
	}
	if length < 0 || length > maxMessage {
		return nil, fmt.Errorf("invalid content length")
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func writeMsg(w io.Writer, body []byte) error {
	if _, err := fmt.Fprintf(w, "Content-Length: %d\r\n\r\n", len(body)); err != nil {
		return err
	}
	_, err := w.Write(body)
	return err
}
