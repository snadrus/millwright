package geom

import "testing"

func TestDistSegAABB(t *testing.T) {
	boxMin := Vec3{}
	boxMax := Vec3{1, 1, 1}

	if d := DistSegAABB(Vec3{-1, 0.5, 0.5}, Vec3{2, 0.5, 0.5}, boxMin, boxMax); d != 0 {
		t.Fatalf("segment through box distance = %g, want 0", d)
	}
	if d := DistSegAABB(Vec3{0, 0, 5}, Vec3{3, 0, 5}, boxMin, boxMax); !Nearly(d, 4, 1e-6) {
		t.Fatalf("segment above box distance = %g, want 4", d)
	}
	if d := DistSegAABB(Vec3{-2, 0.5, 0.5}, Vec3{-0.1, 0.5, 0.5}, boxMin, boxMax); !Nearly(d, 0.1, 1e-4) {
		t.Fatalf("segment short of box distance = %g, want 0.1", d)
	}
	if d := DistPointAABB(Vec3{2, -1, 0.5}, boxMin, boxMax); !Nearly(d, mathHyp(1, 1), 1e-9) {
		t.Fatalf("point distance = %g", d)
	}
}

func mathHyp(a, b float64) float64 {
	return DistPointAABB(Vec3{a, b, 0}, Vec3{}, Vec3{})
}
