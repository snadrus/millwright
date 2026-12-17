package gcode

import (
	"math"
	"testing"

	"cncsim/internal/geom"
	"cncsim/internal/model"
)

func TestToolAxis(t *testing.T) {
	v := ToolAxis(0, 0, 0)
	if !geom.Nearly(v.X, 0, 1e-9) || !geom.Nearly(v.Y, 0, 1e-9) || !geom.Nearly(v.Z, 1, 1e-9) {
		t.Fatalf("vertical = %+v", v)
	}
	v = ToolAxis(90, 0, 0)
	if !geom.Nearly(v.X, 0, 1e-9) || !geom.Nearly(v.Y, 1, 1e-9) || !geom.Nearly(v.Z, 0, 1e-9) {
		t.Fatalf("A90 = %+v, want +Y", v)
	}
	v = ToolAxis(0, 90, 0)
	if !geom.Nearly(v.X, 1, 1e-9) || !geom.Nearly(v.Y, 0, 1e-9) || !geom.Nearly(v.Z, 0, 1e-9) {
		t.Fatalf("B90 = %+v, want +X", v)
	}
	v = ToolAxis(90, 0, 90)
	if !geom.Nearly(v.X, -1, 1e-9) || !geom.Nearly(v.Y, 0, 1e-9) || !geom.Nearly(v.Z, 0, 1e-9) {
		t.Fatalf("A90 C90 = %+v, want -X", v)
	}
	v = ToolAxis(-90, 0, 0)
	if !geom.Nearly(v.Y, -1, 1e-9) || !geom.Nearly(v.Z, 0, 1e-6) {
		t.Fatalf("A-90 = %+v, want -Y", v)
	}
}

func TestArcQuarterCW(t *testing.T) {
	p := Interpret("G21 G90 G17\nG0 X10 Y0\nG2 X0 Y-10 I-10 J0\n", Config{})
	arc := lastKind(t, p, "arc")
	if math.Abs(arc.Sweep-(-math.Pi/2)) > 1e-6 {
		t.Fatalf("sweep = %g, want -π/2", arc.Sweep)
	}
	if math.Abs(arc.To.X) > 1e-6 || math.Abs(arc.To.Y+10) > 1e-6 {
		t.Fatalf("end = %+v", arc.To)
	}
	pts := arc.Sample(0.2)
	mid := pts[len(pts)/2]
	// 45° into a clockwise quarter from +X is (cos -45, sin -45) * 10.
	if math.Abs(mid[0]-10*math.Cos(-math.Pi/4)) > 0.15 || math.Abs(mid[1]-10*math.Sin(-math.Pi/4)) > 0.15 {
		t.Fatalf("midpoint = %v, want about (7.07, -7.07)", mid)
	}
	for _, pt := range pts {
		r := math.Hypot(pt[0], pt[1])
		if math.Abs(r-10) > 0.05 {
			t.Fatalf("point %v off the circle (r=%g)", pt, r)
		}
	}
}

func TestArcRWordAndMajor(t *testing.T) {
	p := Interpret("G21 G90 G17\nG0 X10 Y0\nG3 X0 Y10 R10\n", Config{})
	arc := lastKind(t, p, "arc")
	if math.Abs(arc.Sweep-math.Pi/2) > 1e-5 {
		t.Fatalf("minor sweep = %g", arc.Sweep)
	}
	if math.Abs(arc.Center.X) > 1e-5 || math.Abs(arc.Center.Y) > 1e-5 {
		t.Fatalf("minor center = %+v, want origin", arc.Center)
	}

	p = Interpret("G21 G90 G17\nG0 X10 Y0\nG3 X0 Y10 R-10\n", Config{})
	arc = lastKind(t, p, "arc")
	if math.Abs(arc.Sweep-3*math.Pi/2) > 1e-4 {
		t.Fatalf("major sweep = %g, want 3π/2", arc.Sweep)
	}
	if math.Abs(arc.Center.X-10) > 1e-4 || math.Abs(arc.Center.Y-10) > 1e-4 {
		t.Fatalf("major center = %+v, want (10,10)", arc.Center)
	}
}

func TestFullCircleAndHelixAndG18(t *testing.T) {
	p := Interpret("G21 G90 G17\nG0 X10 Y0\nG2 X10 Y0 I-10 J0\n", Config{})
	arc := lastKind(t, p, "arc")
	if math.Abs(arc.Sweep+2*math.Pi) > 1e-6 {
		t.Fatalf("full circle sweep = %g", arc.Sweep)
	}
	if math.Abs(arc.Length()-20*math.Pi) > 1e-4 {
		t.Fatalf("full circle length = %g", arc.Length())
	}

	p = Interpret("G21 G90 G17\nG0 X10 Y0 Z0\nG2 X0 Y-10 Z-5 I-10 J0\n", Config{})
	arc = lastKind(t, p, "arc")
	pts := arc.Sample(0.25)
	mid := pts[len(pts)/2]
	if math.Abs(mid[2]+2.5) > 0.15 {
		t.Fatalf("helical mid Z = %g, want -2.5", mid[2])
	}
	want := math.Hypot(10*math.Pi/2, 5)
	if math.Abs(arc.Length()-want) > 1e-3 {
		t.Fatalf("helix length = %g, want %g", arc.Length(), want)
	}

	p = Interpret("G21 G90 G18\nG0 X10 Y2 Z0\nG2 X0 Z-10 I-10 K0\n", Config{})
	arc = lastKind(t, p, "arc")
	if arc.Plane != 18 {
		t.Fatalf("plane %d", arc.Plane)
	}
	if math.Abs(arc.Sweep+math.Pi/2) > 1e-5 {
		t.Fatalf("G18 sweep = %g", arc.Sweep)
	}
	pts = arc.Sample(0.2)
	mid = pts[len(pts)/2]
	if math.Abs(mid[0]-7.071) > 0.2 || math.Abs(mid[2]+7.071) > 0.2 || math.Abs(mid[1]-2) > 1e-6 {
		t.Fatalf("G18 midpoint = %v", mid)
	}
}

func TestUnitsOffsetsIncremental(t *testing.T) {
	p := Interpret("G20 G90\nG0 X1 Y0 Z0.5\n", Config{})
	m := lastKind(t, p, "rapid")
	if math.Abs(m.To.X-25.4) > 1e-6 || math.Abs(m.To.Z-12.7) > 1e-6 {
		t.Fatalf("inch move landed at %+v", m.To)
	}

	p = Interpret("G21 G90 G55\nG0 X0 Y0 Z0\n", Config{
		Offsets: map[int]geom.Vec3{55: {X: 10, Y: -4, Z: 2}},
	})
	m = lastKind(t, p, "rapid")
	if math.Abs(m.To.X-10) > 1e-9 || math.Abs(m.To.Y+4) > 1e-9 || math.Abs(m.To.Z-2) > 1e-9 {
		t.Fatalf("G55 = %+v", m.To)
	}

	p = Interpret("G21 G90\nG0 X5 Y5 Z5\nG91\nG1 X1 Y-2 Z0.5 F100\n", Config{})
	m = lastKind(t, p, "linear")
	if math.Abs(m.To.X-6) > 1e-9 || math.Abs(m.To.Y-3) > 1e-9 || math.Abs(m.To.Z-5.5) > 1e-9 {
		t.Fatalf("incremental = %+v", m.To)
	}
	if math.Abs(m.Feed-100) > 1e-9 {
		t.Fatalf("feed %g", m.Feed)
	}
}

func TestCannedCycles(t *testing.T) {
	p := Interpret("G21 G90\nG0 X0 Y0 Z10\nG81 X10 Y10 Z-5 R2 F100\nX20\nG80\n", Config{Start: geom.Pose{Z: 10}})
	var zs []float64
	var feeds int
	for _, m := range p.Motions {
		if m.Kind == "linear" {
			feeds++
			zs = append(zs, m.To.Z)
			if math.Abs(m.Feed-100) > 1e-9 {
				t.Fatalf("drill feed %g", m.Feed)
			}
		}
	}
	if feeds != 2 || math.Abs(zs[0]+5) > 1e-9 || math.Abs(zs[1]+5) > 1e-9 {
		t.Fatalf("G81 feeds = %v (n=%d)", zs, feeds)
	}
	// Second hole retracts to the original initial plane, X=20.
	last := p.Motions[len(p.Motions)-1]
	if math.Abs(last.To.X-20) > 1e-9 || math.Abs(last.To.Z-10) > 1e-9 || last.Kind != "rapid" {
		t.Fatalf("retract = %+v kind %s", last.To, last.Kind)
	}

	p = Interpret("G21 G91\nG81 X10 Y0 Z-8 R-2 F80\n", Config{Start: geom.Pose{Z: 10}})
	var cut *Motion
	for i := range p.Motions {
		if p.Motions[i].Kind == "linear" {
			cut = &p.Motions[i]
		}
	}
	if cut == nil || math.Abs(cut.To.X-10) > 1e-9 || math.Abs(cut.To.Z) > 1e-9 {
		t.Fatalf("G91 cycle cut = %+v", cut)
	}

	p = Interpret("G21 G90\nG83 X5 Y5 Z-6 R2 Q2 F80\nG80\n", Config{Start: geom.Pose{Z: 10}})
	var peckZ []float64
	for _, m := range p.Motions {
		if m.Kind == "linear" {
			peckZ = append(peckZ, m.To.Z)
		}
	}
	want := []float64{0, -2, -4, -6}
	if len(peckZ) != len(want) {
		t.Fatalf("peck depths %v, want %v", peckZ, want)
	}
	for i := range want {
		if math.Abs(peckZ[i]-want[i]) > 1e-6 {
			t.Fatalf("peck depths %v, want %v", peckZ, want)
		}
	}
}

func TestFiveAxisWordsAndToolChange(t *testing.T) {
	src := "G21 G90\nT2 M6\nS12000 M3\nG0 X0 Y0 Z20 A90 B0 C0\nG1 Y5 F200\n"
	p := Interpret(src, Config{Tools: map[int]model.Tool{
		2: {Number: 2, Diameter: 8, Flutes: 4, Kind: "flat", StickOut: 30, FluteLength: 18},
	}})
	var cut *Motion
	for i := range p.Motions {
		if p.Motions[i].Kind == "linear" {
			cut = &p.Motions[i]
		}
	}
	if cut == nil {
		t.Fatal("missing cut")
	}
	if cut.From.A != 90 || cut.To.A != 90 {
		t.Fatalf("A word not retained: %+v -> %+v", cut.From, cut.To)
	}
	if math.Abs(cut.Tool.Diameter-8) > 1e-9 || !cut.SpindleOn || math.Abs(cut.RPM-12000) > 1e-9 {
		t.Fatalf("tool/spindle = %+v rpm %g on %v", cut.Tool, cut.RPM, cut.SpindleOn)
	}
	axis := ToolAxis(cut.To.A, cut.To.B, cut.To.C)
	if math.Abs(axis.Y-1) > 1e-6 {
		t.Fatalf("axis %+v", axis)
	}
}

func TestArcErrorFallsBack(t *testing.T) {
	p := Interpret("G21 G90\nG2 X10 Y0 I0 J1\n", Config{})
	found := false
	for _, d := range p.Diags {
		if d.Kind == "arc_error" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected arc_error diagnostic")
	}
	m := lastKind(t, p, "linear")
	if math.Abs(m.To.X-10) > 1e-9 {
		t.Fatalf("fallback end %+v", m.To)
	}
}

func lastKind(t *testing.T, p Program, kind string) Motion {
	t.Helper()
	for i := len(p.Motions) - 1; i >= 0; i-- {
		if p.Motions[i].Kind == kind {
			return p.Motions[i]
		}
	}
	t.Fatalf("no %s motion in %+v", kind, p.Motions)
	return Motion{}
}
