// Package samples holds the three programs shipped with the verifier.
package samples

import (
	"fmt"
	"strings"

	"cncsim/internal/geom"
	"cncsim/internal/model"
)

// Sample is a named program plus the setup it was posted for.
type Sample struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Summary string        `json:"summary"`
	Expect  string        `json:"expect"`
	Request model.Request `json:"request"`
}

// All returns the bundled programs in display order.
func All() []Sample {
	return []Sample{Bracket(), Crash(), FiveAxis()}
}

// Get returns one sample by id.
func Get(id string) (Sample, bool) {
	for _, s := range All() {
		if s.ID == id {
			return s, true
		}
	}
	return Sample{}, false
}

func limits(aMin, aMax float64) model.Limits {
	return model.Limits{
		X: [2]float64{-200, 250}, Y: [2]float64{-80, 200}, Z: [2]float64{-80, 120},
		A: [2]float64{aMin, aMax}, B: [2]float64{-120, 120}, C: [2]float64{-360, 360},
		WarnDeflectionUM: 25, MaxDeflectionUM: 75, SpindleKW: 7.5,
		AllowBendMPa: 600, RapidFeed: 12000, RotaryRapid: 5000,
	}
}

func tool(n int, name, kind string, dia float64, flutes int, stick, flute, holder float64) model.Tool {
	return model.Tool{
		Number: n, Name: name, Kind: kind, Diameter: dia, Flutes: flutes,
		StickOut: stick, FluteLength: flute, ShankDiameter: dia,
		HolderDiameter: holder, HolderLength: 36, Grade: "carbide",
		PointAngle: map[bool]float64{true: 118}[kind == "drill"],
	}
}

// Bracket is a 3-axis 6061 pocketed aerospace bracket: face, rough, finish, drill.
func Bracket() Sample {
	return Sample{
		ID:      "bracket",
		Name:    "Aerospace pocket bracket",
		Summary: "6061-T6, 120×80×20 mm. Face, 8 mm pocket with stepdown roughing, 8 mm finish, four through holes. Posted to run clean.",
		Expect:  "pass",
		Request: model.Request{
			GCode:    bracketCode(),
			Material: "6061-T6",
			Stock:    model.Box{Min: geom.Vec3{Z: -20}, Max: geom.Vec3{X: 120, Y: 80}},
			Cell:     1.0,
			Fixtures: []model.Fixture{
				{Name: "vise jaw A", Min: geom.Vec3{X: -2, Y: -26, Z: -20}, Max: geom.Vec3{X: 122, Y: -1.5, Z: -8}},
				{Name: "vise jaw B", Min: geom.Vec3{X: -2, Y: 81.5, Z: -20}, Max: geom.Vec3{X: 122, Y: 106, Z: -8}},
			},
			Tools: []model.Tool{
				tool(1, "10 mm rougher", "flat", 10, 3, 30, 22, 42),
				tool(2, "8 mm finisher", "flat", 8, 4, 22, 16, 40),
				tool(3, "8 mm drill", "drill", 8, 2, 36, 28, 40),
			},
			Limits: limits(-120, 120),
		},
	}
}

func bracketCode() string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	w("%%")
	w("(Millwright sample 1 — 6061-T6 aerospace pocket bracket)")
	w("(Stock X0..120 Y0..80 Z-20..0. Top of stock is Z0. G54 at the stock corner.)")
	w("G21 G90 G17 G40 G49 G80 G54")
	w("G0 Z40")
	w("(T1 10 mm 3-flute — face and rough the pocket)")
	w("T1 M6")
	w("S7500 M3")
	y := 14.0
	dir := 1.0
	for y <= 66.01 {
		x0, x1 := -12.0, 132.0
		if dir < 0 {
			x0, x1 = 132, -12
		}
		w("G0 X%.3f Y%.3f Z5", x0, y)
		w("G1 Z-0.4 F280")
		w("G1 X%.3f F1400", x1)
		w("G0 Z5")
		y += 7
		dir = -dir
	}
	w("(Pocket X22..98 Y20..60, 8 mm deep, 1.5 mm finish stock, 6 mm stepover)")
	x0, x1 := 28.5, 91.5
	y0, y1 := 26.5, 53.5
	for _, z := range []float64{-2, -4, -6, -7.5} {
		w("G0 X%.3f Y%.3f Z5", x0, (y0+y1)/2)
		w("G1 Z%.3f F240", z+1.2)
		w("G1 X%.3f Z%.3f F320", x0+16, z)
		yy := y0
		d := 1.0
		first := true
		for {
			if yy > y1 {
				yy = y1
			}
			xs, xe := x0, x1
			if d < 0 {
				xs, xe = x1, x0
			}
			if first {
				w("G1 X%.3f Y%.3f F900", xs, yy)
				first = false
			} else {
				w("G1 X%.3f Y%.3f F1000", xs, yy)
			}
			w("G1 X%.3f F1200", xe)
			if yy >= y1-0.01 {
				break
			}
			yy += 6
			d = -d
		}
		w("G0 Z5")
	}
	w("M5")
	w("(T2 8 mm 4-flute — floor skim, then one wall contour)")
	w("T2 M6")
	w("S11000 M3")
	w("G0 X50 Y40 Z5")
	w("G1 Z-8 F180")
	w("G1 X70 F700")
	w("G1 Y48")
	w("G1 X40")
	w("G1 Y32")
	w("G1 X60")
	w("G1 X26 Y24 F400")
	w("G1 Y56 F480")
	w("G1 X94")
	w("G1 Y24")
	w("G1 X26")
	w("G0 Z20")
	w("M5")
	w("(T3 8 mm drill — four through holes in the flange)")
	w("T3 M6")
	w("S4200 M3")
	w("G98")
	w("G81 X32 Y12 Z-22 R2 F160")
	w("X88")
	w("X88 Y68")
	w("X32")
	w("G80")
	w("G0 Z40")
	w("M5")
	w("M30")
	w("%%")
	return b.String()
}

// Crash is the deliberate mistake program: rapid into stock, a vise hit,
// and a slender full-width slot that over-deflects.
func Crash() Sample {
	lim := limits(-120, 120)
	lim.MaxDeflectionUM = 80
	lim.WarnDeflectionUM = 30
	lim.AllowBendMPa = 500
	return Sample{
		ID:      "crash",
		Name:    "Crash and overload demo",
		Summary: "Intentional scrap: a rapid plunges into stock, a feed hits the vise jaw, and a 6 mm tool at 48 mm stick-out slot-mills 1018 steel.",
		Expect:  "fail",
		Request: model.Request{
			GCode:    crashCode(),
			Material: "1018",
			Stock:    model.Box{Min: geom.Vec3{Z: -25}, Max: geom.Vec3{X: 100, Y: 60}},
			Cell:     1.0,
			Fixtures: []model.Fixture{
				{Name: "vise jaw A", Min: geom.Vec3{X: 8, Y: -18, Z: -25}, Max: geom.Vec3{X: 92, Y: 3, Z: -4}},
				{Name: "vise jaw B", Min: geom.Vec3{X: 8, Y: 57, Z: -25}, Max: geom.Vec3{X: 92, Y: 78, Z: -4}},
			},
			Tools: []model.Tool{
				tool(1, "10 mm rough", "flat", 10, 4, 28, 20, 40),
				tool(9, "6 mm long reach", "flat", 6, 2, 48, 18, 38),
			},
			Limits: lim,
		},
	}
}

func crashCode() string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	w("%%")
	w("(Millwright sample 2 — crash and overload demo)")
	w("(These mistakes are intentional. The verifier should flag every one.)")
	w("G21 G90 G17 G40 G49 G80 G54")
	w("G0 Z30")
	w("T1 M6")
	w("S6000 M3")
	w("(Light pocket so the part is obviously a workpiece, not a blank)")
	w("G0 X18 Y18 Z5")
	w("G1 Z-4 F200")
	w("G1 X40 F800")
	w("G1 Y32")
	w("G1 X18")
	w("G1 Y18")
	w("G0 Z20")
	w("(MISTAKE 1 — rapid straight into uncut stock)")
	w("G0 X75 Y40 Z-8")
	w("G0 Z25")
	w("(MISTAKE 2 — feed the cutter into the front vise jaw)")
	w("G0 X50 Y12 Z8")
	w("G1 Z-12 F180")
	w("G1 Y-6 F150")
	w("G0 Z25")
	w("(MISTAKE 3 — full-width slot with a long slender endmill in steel)")
	w("T9 M6")
	w("S6000 M3")
	w("G0 X12 Y46 Z5")
	w("G1 Z-4 F160")
	w("G1 X88 F700")
	w("G0 Z30")
	w("(MISTAKE 4 — A-axis past the trunnion limit)")
	w("G0 A150")
	w("G0 A0")
	w("M5")
	w("M30")
	w("%%")
	return b.String()
}

// FiveAxis is an indexed 3+2 cube: top, +Y face (A90), +X face (B90).
func FiveAxis() Sample {
	return Sample{
		ID:      "fiveaxis",
		Name:    "3+2 manifold block",
		Summary: "50 mm cube. Top pocket, then A90 and B90 indexed faces. TCP mode: A+ sends the holder toward +Y, B+ toward +X.",
		Expect:  "pass",
		Request: model.Request{
			GCode:    fiveCode(),
			Material: "6061-T6",
			Stock:    model.Box{Min: geom.Vec3{X: -25, Y: -25, Z: -25}, Max: geom.Vec3{X: 25, Y: 25, Z: 25}},
			Cell:     0.9,
			Fixtures: []model.Fixture{
				{Name: "fixture plate", Min: geom.Vec3{X: -32, Y: -32, Z: -42}, Max: geom.Vec3{X: 32, Y: 32, Z: -25}},
				{Name: "toe clamp", Min: geom.Vec3{X: -16, Y: -42, Z: -25}, Max: geom.Vec3{X: 16, Y: -25, Z: -12}},
			},
			Tools: []model.Tool{
				tool(1, "8 mm flat", "flat", 8, 4, 26, 18, 36),
			},
			Limits: limits(-120, 120),
		},
	}
}

func fiveCode() string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	w("%%")
	w("(Millwright sample 3 — indexed 3+2 manifold block)")
	w("(Stock is a 50 mm cube centered on the origin. XYZ is the tool tip.)")
	w("(A+ pitches the holder toward +Y. B+ pitches the holder toward +X.)")
	w("G21 G90 G17 G40 G49 G54 G80")
	w("G0 A0 B0 C0")
	w("G0 Z55")
	w("T1 M6")
	w("S9000 M3")
	w("(Top face, 3 mm pocket)")
	w("G0 X-8 Y-8 Z32")
	w("G1 Z22 F200")
	w("G1 X8 F420")
	w("G1 Y8")
	w("G1 X-8")
	w("G1 Y-8")
	w("G0 Z55")
	w("(Index A90 and skim the +Y face. Approach stays outside the cube.)")
	w("G0 X0 Y0")
	w("G0 A90")
	w("G0 X-8 Y42 Z55")
	w("G0 Z-6")
	w("G1 Y23 F250")
	w("G1 X8 F400")
	w("G0 Y42")
	w("G0 Z55")
	w("G0 A0")
	w("(Index B90 and skim the +X face)")
	w("G0 X0 Y0")
	w("G0 B90")
	w("G0 X42 Y-6 Z55")
	w("G0 Z-4")
	w("G1 X23 F250")
	w("G1 Y8 F400")
	w("G0 X42")
	w("G0 Z55")
	w("G0 B0")
	w("M5")
	w("M30")
	w("%%")
	return b.String()
}
