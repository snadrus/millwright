//go:build !(js && wasm)

package simcore_test

import (
	"math"
	"os"
	"testing"

	"cncsim/internal/simcore"
)

func requireSimcore(t *testing.T) *simcore.Client {
	t.Helper()
	if os.Getenv("MILLWRIGHT_SKIP_SIMCORE") == "1" {
		t.Skip("MILLWRIGHT_SKIP_SIMCORE=1")
	}
	if !simcore.Available() {
		t.Skip("simcore binary not found; run `make simcore` first")
	}
	c, err := simcore.Start("", 0)
	if err != nil {
		t.Fatalf("start simcore: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestSimcoreVersionAndMaterials(t *testing.T) {
	c := requireSimcore(t)
	ver, err := c.Version()
	if err != nil || ver == "" {
		t.Fatalf("version: %q %v", ver, err)
	}
	for _, id := range []string{"al_6061_t6", "al_7075_t6", "steel_1018", "steel_4140", "ss_304", "ti_6al_4v"} {
		card, err := c.Material(id)
		if err != nil {
			t.Fatalf("material %s: %v", id, err)
		}
		if card.YoungsModulusMPa <= 0 || card.YieldStrengthMPa <= 0 || card.DensityGCm3 <= 0 {
			t.Fatalf("card %s incomplete: %+v", id, card)
		}
		if card.CNCCutting == nil || card.CNCCutting.KtCMPa <= 0 {
			t.Fatalf("card %s missing cutting params", id)
		}
	}
}

func TestSimcoreBVHClearance(t *testing.T) {
	c := requireSimcore(t)
	a := simcore.Mesh{
		Vertices:  [][3]float64{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}},
		Triangles: [][3]uint32{{0, 1, 2}},
	}
	clear := simcore.Mesh{
		Vertices:  [][3]float64{{0, 0, 1.5}, {1, 0, 1.5}, {0, 1, 1.5}},
		Triangles: [][3]uint32{{0, 1, 2}},
	}
	hit, err := c.Clearance(a, clear)
	if err != nil {
		t.Fatal(err)
	}
	if hit.Clash || math.Abs(hit.DistanceMM-1.5) > 1e-9 {
		t.Fatalf("clearance = %+v", hit)
	}

	clashMesh := simcore.Mesh{
		Vertices:  [][3]float64{{0, 0, 0.1}, {1, 0, 0.1}, {0, 1, 0.1}},
		Triangles: [][3]uint32{{0, 1, 2}},
	}
	// Holder-like capsule vs fixture box (oracle-style).
	holder := simcore.CapsuleMesh([3]float64{0, 0, 0}, [3]float64{0, 0, 40}, 20, 16)
	fixture := simcore.BoxMesh([3]float64{15, -20, 0}, [3]float64{30, 20, 40})
	hit, err = c.Clearance(holder, fixture)
	if err != nil {
		t.Fatal(err)
	}
	if !hit.Clash {
		t.Fatalf("expected holder/fixture clash, got %+v", hit)
	}
	_ = clashMesh
}

func TestSimcoreToolAndThinWallDeflection(t *testing.T) {
	c := requireSimcore(t)
	// Tip-loaded Cowper circular: F=100 N, L=40, D=10, E=600000.
	defl, err := c.ToolDeflectionUM(100, 40, 10, 600000, 0.22)
	if err != nil {
		t.Fatal(err)
	}
	if defl < 5 || defl > 12 {
		t.Fatalf("tool deflection %.3f µm out of expected band", defl)
	}
	wall, err := c.ThinWallDeflectionUM("al_6061_t6", 100, 40, 3, 20)
	if err != nil {
		t.Fatal(err)
	}
	if wall <= 0 {
		t.Fatalf("thin-wall FEA deflection = %g", wall)
	}
}
