package physics

import (
	"math"
	"testing"
)

func TestMillClosedForm(t *testing.T) {
	// Full slot, linear specific pressure (mc = 0), no edge force.
	// Ft = N * ap / (2π) * Kt * fz * (cos 0 - cos π) = N * ap * Kt * fz / π
	mat := Material{Ktc: 1000}
	const (
		n  = 2
		ap = 4.0
		fz = 0.05
		d  = 10.0
	)
	feed := fz * 1000 * n
	got := Mill(mat, d, 1000, feed, n, d, ap)
	want := float64(n) * ap * 1000 * fz / math.Pi
	if math.Abs(got.Ft-want) > 1e-6 {
		t.Fatalf("Ft = %g, want %g", got.Ft, want)
	}
	if math.Abs(got.ChipLoad-fz) > 1e-12 {
		t.Fatalf("chip load = %g", got.ChipLoad)
	}
	if got.PowerKW <= 0 || got.TorqueNm <= 0 {
		t.Fatalf("expected positive power and torque, got %+v", got)
	}
	// Power identity: P = T * ω.
	omega := 1000 * 2 * math.Pi / 60
	if math.Abs(got.PowerKW-got.TorqueNm*omega/1000) > 1e-9 {
		t.Fatalf("power/torque mismatch: %+v", got)
	}
}

func TestZeroEngagement(t *testing.T) {
	mat := Lookup("6061-T6")
	got := Mill(mat, 10, 8000, 1200, 4, 0, 2)
	if got.Ft != 0 || got.PeakResultant != 0 || got.PowerKW != 0 {
		t.Fatalf("air cut produced force: %+v", got)
	}
	if DeflectionUM(0, 30, 10, 2, 600000) != 0 {
		t.Fatal("zero force should not deflect")
	}
}

func TestKienzleExponent(t *testing.T) {
	if math.Abs(SpecificShear(800, 1, 0.2)-800) > 1e-9 {
		t.Fatal("kc at 1 mm must equal kc1.1")
	}
	thin := SpecificShear(800, 0.05, 0.2)
	if thin <= 800 {
		t.Fatalf("thin-chip specific pressure = %g, want > 800", thin)
	}
	// mc = 0 is ordinary specific force, independent of chip thickness.
	if SpecificShear(800, 0.05, 0) != 800 {
		t.Fatal("mc 0 should ignore chip thickness")
	}
}

func TestDeflectionCantilever(t *testing.T) {
	const (
		F = 100.0
		L = 40.0
		d = 10.0
		E = 600000.0
	)
	I := math.Pi * math.Pow(d, 4) / 64
	// Point load at the free end: δ = F L^3 / (3 E I)
	wantMM := F * L * L * L / (3 * E * I)
	gotUM := DeflectionUM(F, L, d, 0, E)
	if math.Abs(gotUM-wantMM*1000) > 1e-6 {
		t.Fatalf("deflection = %g µm, want %g µm", gotUM, wantMM*1000)
	}
	// A shorter moment arm (engagement at the tip of a long stick-out) moves less
	// than the same force applied as if the whole stick-out were the lever
	// only when ap pulls the resultant back. Compare against the hand formula.
	ap := 4.0
	a := L - ap/2
	wantMid := F * a * a * (3*L - a) / (6 * E * I) * 1000
	gotMid := DeflectionUM(F, L, d, ap, E)
	if math.Abs(gotMid-wantMid) > 1e-6 {
		t.Fatalf("mid-engagement deflection = %g, want %g", gotMid, wantMid)
	}
	if gotMid >= gotUM {
		t.Fatalf("load at mid-flute should deflect less than a tip load: %g >= %g", gotMid, gotUM)
	}
}

func TestDrillScales(t *testing.T) {
	mat := Material{Ktc: 800}
	a := Drill(mat, 10, 4000, 200)
	b := Drill(mat, 10, 4000, 400)
	if math.Abs(b.Fa-2*a.Fa) > 1e-6 || math.Abs(b.TorqueNm-2*a.TorqueNm) > 1e-9 {
		t.Fatalf("drill load should double with feed: %+v %+v", a, b)
	}
	if a.PowerKW <= 0 {
		t.Fatal("expected drill power")
	}
}

func TestLookup(t *testing.T) {
	if Lookup("stainless").ID != "304" || Lookup("ti").ID != "Ti-6Al-4V" {
		t.Fatal(Lookup("stainless"), Lookup("ti"))
	}
	if Lookup("nope").ID != "6061-T6" {
		t.Fatal(Lookup("nope"))
	}
}
