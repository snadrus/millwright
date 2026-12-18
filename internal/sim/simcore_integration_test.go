//go:build !(js && wasm)

package sim_test

import (
	"os"
	"testing"

	"cncsim/internal/samples"
	"cncsim/internal/sim"
	"cncsim/internal/simcore"
)

func TestSamplesUseSimcoreWhenAvailable(t *testing.T) {
	if os.Getenv("MILLWRIGHT_SKIP_SIMCORE") == "1" {
		t.Skip("MILLWRIGHT_SKIP_SIMCORE=1")
	}
	if !simcore.Available() {
		t.Skip("simcore binary not found; run `make simcore` first")
	}

	for _, id := range []string{"bracket", "crash", "fiveaxis"} {
		s, ok := samples.Get(id)
		if !ok {
			t.Fatalf("missing sample %s", id)
		}
		res, err := sim.Run(s.Request)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if res.Report.Engine != simcore.EngineSimcore {
			t.Fatalf("%s engine = %q, want simcore", id, res.Report.Engine)
		}
		switch id {
		case "bracket", "fiveaxis":
			if !res.Report.OK {
				t.Fatalf("%s should pass with simcore:\n%s", id, describe(res))
			}
		case "crash":
			if res.Report.OK {
				t.Fatal("crash should fail with simcore")
			}
			for _, kind := range []string{"rapid_into_stock", "fixture_collision", "excessive_deflection"} {
				if !hasKind(res, kind) {
					t.Fatalf("crash missing %s with simcore:\n%s", kind, describe(res))
				}
			}
		}
	}
}
