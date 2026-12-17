// Package cli is the cncsim command line: serve, verify, simulate, mcp, samples.
package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"cncsim/internal/geom"
	"cncsim/internal/mcp"
	"cncsim/internal/model"
	"cncsim/internal/samples"
	"cncsim/internal/server"
	"cncsim/internal/sim"
)

// Run executes one invocation. args is os.Args[1:].
func Run(args []string, in io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stderr, usage)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	switch args[0] {
	case "serve":
		return cmdServe(args[1:], stderr)
	case "verify", "simulate":
		return cmdVerify(args[1:], in, stdout, stderr)
	case "mcp":
		if err := mcp.Serve(in, stdout); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		return 0
	case "samples":
		for _, s := range samples.All() {
			fmt.Fprintf(stdout, "%s\t%s\t%s\n", s.ID, s.Expect, s.Name)
		}
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n%s", args[0], usage)
		return 2
	}
}

func cmdServe(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("addr", "127.0.0.1:8080", "listen address")
	dir := fs.String("dir", "", "UI directory (default web/assets)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	root := *dir
	if root == "" {
		root = findAssets()
	}
	fmt.Fprintf(stderr, "Millwright listening on http://%s\n", *addr)
	fmt.Fprintf(stderr, "serving %s\n", root)
	if err := server.Listen(*addr, root); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	return 0
}

func cmdVerify(args []string, in io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	sampleID := fs.String("sample", "", "bundled program: bracket, crash, fiveaxis")
	file := fs.String("file", "", "G-code file, or - for stdin")
	material := fs.String("material", "", "override stock alloy")
	stock := fs.String("stock", "", "minx,miny,minz,maxx,maxy,maxz millimetres")
	cell := fs.Float64("cell", 0, "dexel cell size in millimetres")
	frames := fs.Int("frames", 0, "stock mesh frames to include (0-16)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	req, err := loadRequest(*sampleID, *file, *material, *stock, *cell, *frames, in)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	res, err := sim.Run(req)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	b, err := sim.MarshalResult(res, *frames > 0)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	stdout.Write(b)
	stdout.Write([]byte("\n"))
	if !res.Report.OK {
		return 1
	}
	return 0
}

func loadRequest(sampleID, file, material, stock string, cell float64, frames int, in io.Reader) (model.Request, error) {
	var req model.Request
	if sampleID != "" {
		s, ok := samples.Get(sampleID)
		if !ok {
			return req, fmt.Errorf("unknown sample %q", sampleID)
		}
		req = s.Request
	}
	switch {
	case file == "-":
		b, err := io.ReadAll(io.LimitReader(in, 2<<20))
		if err != nil {
			return req, err
		}
		req.GCode = string(b)
	case file != "":
		b, err := os.ReadFile(file)
		if err != nil {
			return req, err
		}
		req.GCode = string(b)
	}
	if strings.TrimSpace(req.GCode) == "" {
		return req, fmt.Errorf("provide --sample or --file")
	}
	if material != "" {
		req.Material = material
	}
	if req.Material == "" {
		req.Material = "6061-T6"
	}
	if stock != "" {
		box, err := parseStock(stock)
		if err != nil {
			return req, err
		}
		req.Stock = box
	}
	if req.Stock.Max.X <= req.Stock.Min.X || req.Stock.Max.Y <= req.Stock.Min.Y || req.Stock.Max.Z <= req.Stock.Min.Z {
		req.Stock = model.Box{Min: geom.Vec3{Z: -25}, Max: geom.Vec3{X: 100, Y: 80}}
	}
	if cell > 0 {
		req.Cell = cell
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

func parseStock(s string) (model.Box, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 6 {
		return model.Box{}, fmt.Errorf("stock needs 6 comma-separated numbers")
	}
	var v [6]float64
	for i, p := range parts {
		n, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return model.Box{}, fmt.Errorf("stock: %w", err)
		}
		v[i] = n
	}
	return model.Box{
		Min: geom.Vec3{X: v[0], Y: v[1], Z: v[2]},
		Max: geom.Vec3{X: v[3], Y: v[4], Z: v[5]},
	}, nil
}

func findAssets() string {
	candidates := []string{"web/assets"}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "web", "assets"))
	}
	for _, c := range candidates {
		if st, err := os.Stat(filepath.Join(c, "index.html")); err == nil && !st.IsDir() {
			return c
		}
	}
	return "web/assets"
}

const usage = `Millwright — CNC G-code verification and cutting-physics simulator

Usage:
  cncsim serve [--addr 127.0.0.1:8080] [--dir web/assets]
  cncsim verify|simulate [--sample bracket|crash|fiveaxis] [--file prog.nc]
                         [--material 6061-T6] [--stock minx,miny,minz,maxx,maxy,maxz]
                         [--cell 1] [--frames 0]
  cncsim samples
  cncsim mcp

verify and simulate print a JSON report. Exit 0 when the program is clean,
exit 1 when the verifier found an error (the report is still printed),
exit 2 on usage or input errors.

mcp speaks Model Context Protocol on stdin/stdout (Content-Length JSON-RPC).
Tools: list_samples, get_sample, list_materials, verify_gcode.
`
