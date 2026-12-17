package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cncsim/internal/geom"
	"cncsim/internal/model"
)

func TestAPISamplesMaterialsAndSimulate(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>Millwright</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "probe.wasm"), []byte{0, 0x61, 0x73, 0x6d}, 0o644); err != nil {
		t.Fatal(err)
	}
	h := Handler(dir)
	srv := httptest.NewServer(h)
	defer srv.Close()

	get := func(path string) *http.Response {
		t.Helper()
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := get("/api/health")
	if res.StatusCode != 200 || !strings.Contains(readAll(t, res), `"ok":true`) {
		t.Fatal("health")
	}
	res = get("/api/samples")
	body := readAll(t, res)
	if !strings.Contains(body, "bracket") || !strings.Contains(body, "fiveaxis") {
		t.Fatal("samples")
	}
	res = get("/api/materials")
	if !strings.Contains(readAll(t, res), "Ti-6Al-4V") {
		t.Fatal("materials")
	}
	res = get("/")
	if !strings.Contains(readAll(t, res), "Millwright") {
		t.Fatal("index")
	}
	res = get("/probe.wasm")
	if ct := res.Header.Get("Content-Type"); !strings.Contains(ct, "application/wasm") {
		t.Fatalf("wasm content-type %q", ct)
	}
	res.Body.Close()

	req := model.Request{
		Material: "6061-T6",
		Stock:    model.Box{Max: geom.Vec3{X: 30, Y: 30, Z: 15}},
		Cell:     1,
		GCode:    "G21 G90 G17\nG0 X10 Y10 Z-4\n",
		Tools: []model.Tool{{
			Number: 1, Kind: "flat", Diameter: 10, Flutes: 2, StickOut: 25, FluteLength: 18, Grade: "carbide",
		}},
	}
	raw, _ := json.Marshal(req)
	res, err := http.Post(srv.URL+"/api/simulate", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	simBody := readAll(t, res)
	if res.StatusCode != 200 {
		t.Fatal(simBody)
	}
	if !strings.Contains(simBody, "rapid_into_stock") {
		t.Fatalf("API missed rapid-into-stock: %s", simBody)
	}
	res, err = http.Get(srv.URL + "/api/simulate")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET simulate status %d", res.StatusCode)
	}
	res.Body.Close()
}

func readAll(t *testing.T, res *http.Response) string {
	t.Helper()
	defer res.Body.Close()
	buf := new(bytes.Buffer)
	if _, err := buf.ReadFrom(res.Body); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}
