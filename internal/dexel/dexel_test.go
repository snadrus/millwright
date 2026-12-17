package dexel

import (
	"math"
	"testing"

	"cncsim/internal/geom"
	"cncsim/internal/model"
)

func flat(d, flute float64) model.Tool {
	return model.Tool{Kind: "flat", Diameter: d, FluteLength: flute, Flutes: 4, StickOut: flute + 10, Grade: "carbide"}
}

func TestStockVolumeExact(t *testing.T) {
	g := NewBox(geom.Vec3{}, geom.Vec3{10, 20, 5}, 0.5)
	if math.Abs(g.Volume()-1000) > 1e-6 {
		t.Fatalf("volume %g, want 1000", g.Volume())
	}
	m := g.Mesh()
	if len(m.Indices) < 3 || m.Max.Z < 4.9 {
		t.Fatalf("mesh triangles %d bounds %+v %+v", len(m.Indices)/3, m.Min, m.Max)
	}
}

func TestPlungeVolume(t *testing.T) {
	g := NewBox(geom.Vec3{}, geom.Vec3{30, 30, 20}, 0.25)
	tool := flat(10, 25)
	up := geom.Vec3{Z: 1}
	vol := g.CarveSegment(geom.Vec3{15, 15, 20}, geom.Vec3{15, 15, 10}, up, up, tool)
	want := math.Pi * 25 * 10
	if rel(vol, want) > 0.05 {
		t.Fatalf("plunge volume %g, want %g (%.1f%%)", vol, want, rel(vol, want)*100)
	}
	again := g.CarveSegment(geom.Vec3{15, 15, 10}, geom.Vec3{15, 15, 10}, up, up, tool)
	if again > 1 {
		t.Fatalf("second stamp removed %g", again)
	}
}

func TestSlotVolume(t *testing.T) {
	g := NewBox(geom.Vec3{}, geom.Vec3{40, 30, 10}, 0.25)
	tool := flat(10, 20)
	up := geom.Vec3{Z: 1}
	vol := g.CarveSegment(geom.Vec3{10, 15, 5}, geom.Vec3{30, 15, 5}, up, up, tool)
	// Stadium: 20 mm travel * 10 mm width + π r^2, times 5 mm depth.
	want := (20*10 + math.Pi*25) * 5
	if rel(vol, want) > 0.06 {
		t.Fatalf("slot volume %g, want %g (%.1f%%)", vol, want, rel(vol, want)*100)
	}
}

func TestHorizontalToolVolume(t *testing.T) {
	g := NewBox(geom.Vec3{}, geom.Vec3{40, 40, 40}, 0.3)
	tool := flat(10, 20)
	axis := geom.Vec3{Y: 1}
	// Tip 2 mm inside the +Y face. The cutter body extends toward +Y,
	// so the intersection is a 2 mm slice of a 10 mm cylinder.
	tip := geom.Vec3{X: 20, Y: 38, Z: 20}
	vol := g.CarveSegment(tip, tip, axis, axis, tool)
	want := math.Pi * 25 * 2
	if rel(vol, want) > 0.12 {
		t.Fatalf("horizontal volume %g, want %g (%.1f%%)", vol, want, rel(vol, want)*100)
	}
	if vol < want*0.5 {
		t.Fatalf("horizontal cut barely removed material: %g", vol)
	}
}

func TestBallNoseShallowerAtEdge(t *testing.T) {
	g := NewBox(geom.Vec3{Z: -10}, geom.Vec3{X: 20, Y: 20}, 0.25)
	tool := model.Tool{Kind: "ball", Diameter: 10, FluteLength: 20, Flutes: 2, StickOut: 30}
	up := geom.Vec3{Z: 1}
	g.CarveSegment(geom.Vec3{10, 10, -2}, geom.Vec3{10, 10, -2}, up, up, tool)
	// Center column should be cut to about Z=-2; a column near the radius
	// should remain higher.
	ic, jc, _ := g.index(10, 10)
	centerTop := g.cols[g.at(ic, jc)][0].Hi
	edgeTop := 0.0
	found := false
	g.visit(10, 10, 5, func(i, j int, px, py, d float64) {
		if d > 4 && d < 5 {
			edgeTop = g.cols[g.at(i, j)][0].Hi
			found = true
		}
	})
	if !found || centerTop > -1.5 || edgeTop < centerTop+0.5 {
		t.Fatalf("ball profile center %g edge %g", centerTop, edgeTop)
	}
}

func rel(got, want float64) float64 {
	if want == 0 {
		return math.Abs(got)
	}
	return math.Abs(got-want) / math.Abs(want)
}
