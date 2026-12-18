package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifySamples(t *testing.T) {
	var out, err bytes.Buffer
	code := Run([]string{"verify", "--sample", "bracket"}, strings.NewReader(""), &out, &err)
	if code != 0 {
		t.Fatalf("bracket exit %d\n%s\n%s", code, out.String(), err.String())
	}
	body := out.String()
	if !strings.Contains(body, `"ok": true`) {
		t.Fatal(body)
	}
	if !strings.Contains(body, `"engine"`) {
		t.Fatal("missing engine field:", body)
	}
	out.Reset()
	err.Reset()
	code = Run([]string{"simulate", "--sample", "crash"}, strings.NewReader(""), &out, &err)
	if code != 1 {
		t.Fatalf("crash exit %d, want 1", code)
	}
	body = out.String()
	for _, kind := range []string{"rapid_into_stock", "fixture_collision", "excessive_deflection", `"maxForceN"`, `"maxDeflectionUM"`, `"cycleTimeSec"`} {
		if !strings.Contains(body, kind) {
			t.Fatalf("crash report missing %s", kind)
		}
	}
}

func TestVerifyFileRapid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hit.nc")
	if err := os.WriteFile(path, []byte("G21 G90 G17\nG0 X8 Y8 Z-3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, err bytes.Buffer
	code := Run([]string{"verify", "--file", path, "--stock", "0,0,0,20,20,12", "--cell", "1"}, strings.NewReader(""), &out, &err)
	if code != 1 {
		t.Fatalf("exit %d\n%s\n%s", code, out.String(), err.String())
	}
	if !strings.Contains(out.String(), "rapid_into_stock") {
		t.Fatal(out.String())
	}
}

func TestSamplesAndUsage(t *testing.T) {
	var out, err bytes.Buffer
	if code := Run([]string{"samples"}, strings.NewReader(""), &out, &err); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(out.String(), "fiveaxis") {
		t.Fatal(out.String())
	}
	out.Reset()
	if code := Run([]string{"--help"}, strings.NewReader(""), &out, &err); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(err.String(), "verify_gcode") {
		t.Fatal(err.String())
	}
	if code := Run([]string{"nope"}, strings.NewReader(""), &out, &err); code != 2 {
		t.Fatal(code)
	}
}
