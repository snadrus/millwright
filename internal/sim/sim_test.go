package sim_test

import (
	"strings"
	"testing"

	"cncsim/internal/geom"
	"cncsim/internal/model"
	"cncsim/internal/samples"
	"cncsim/internal/sim"
)

func TestRapidIntoStockAndFixture(t *testing.T) {
	req := model.Request{
		Material: "6061-T6",
		Stock:    model.Box{Min: geom.Vec3{}, Max: geom.Vec3{X: 40, Y: 40, Z: 20}},
		Cell:     0.8,
		Tools: []model.Tool{{
			Number: 1, Kind: "flat", Diameter: 10, Flutes: 4,
			StickOut: 30, FluteLength: 20, HolderDiameter: 40, HolderLength: 30, Grade: "carbide",
		}},
		Fixtures: []model.Fixture{{
			Name: "jaw", Min: geom.Vec3{X: 0, Y: -15, Z: 0}, Max: geom.Vec3{X: 40, Y: 0, Z: 16},
		}},
		Limits: model.Limits{
			X: [2]float64{-50, 50}, Y: [2]float64{-50, 50}, Z: [2]float64{-10, 80},
			A: [2]float64{-90, 90}, B: [2]float64{-90, 90}, C: [2]float64{-180, 180},
			WarnDeflectionUM: 25, MaxDeflectionUM: 200, SpindleKW: 20, AllowBendMPa: 2000,
		},
		GCode: `
G21 G90 G17
T1 M6
S5000 M3
G0 X20 Y20 Z30
G0 Z5
M5
G0 X10 Y-8 Z8
G1 Z8 F100
`,
	}
	res, err := sim.Run(req)
	if err != nil {
		t.Fatal(err)
	}
	if !hasKind(res, "rapid_into_stock") {
		t.Fatalf("missed rapid-into-stock: %+v", kinds(res))
	}
	// The second move feeds the tool into the jaw (Y-8, holder and flute).
	req.GCode = `
G21 G90 G17
T1 M6
S5000 M3
G0 X20 Y20 Z30
G0 Z25
G1 X20 Y-6 Z10 F200
`
	res, err = sim.Run(req)
	if err != nil {
		t.Fatal(err)
	}
	if !hasKind(res, "fixture_collision") {
		t.Fatalf("missed fixture hit: %+v", describe(res))
	}
}

func TestOvertravel(t *testing.T) {
	req := model.Request{
		Material: "6061-T6",
		Stock:    model.Box{Min: geom.Vec3{}, Max: geom.Vec3{X: 20, Y: 20, Z: 10}},
		Cell:     1,
		Tools:    []model.Tool{{Number: 1, Kind: "flat", Diameter: 8, Flutes: 2, StickOut: 20, FluteLength: 16}},
		Limits: model.Limits{
			X: [2]float64{-10, 30}, Y: [2]float64{-10, 30}, Z: [2]float64{-5, 40},
			A: [2]float64{-20, 20}, B: [2]float64{-20, 20}, C: [2]float64{-180, 180},
			MaxDeflectionUM: 500, SpindleKW: 20, AllowBendMPa: 5000,
		},
		GCode: "G21 G90\nG0 Z30\nG0 A45\n",
	}
	res, err := sim.Run(req)
	if err != nil {
		t.Fatal(err)
	}
	if !hasKind(res, "overtravel") {
		t.Fatalf("missed overtravel: %+v", describe(res))
	}
}

func TestBracketIsClean(t *testing.T) {
	s := samples.Bracket()
	res, err := sim.Run(s.Request)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Report.OK {
		t.Fatalf("bracket flagged errors:\n%s", describe(res))
	}
	if res.Report.VolumeRemovedMM3 < 8000 {
		t.Fatalf("bracket removed only %.0f mm³", res.Report.VolumeRemovedMM3)
	}
	if res.Report.MaxDeflectionUM > 40 {
		t.Fatalf("bracket deflection %.1f µm is too high for a clean cut", res.Report.MaxDeflectionUM)
	}
	if res.Report.CycleTimeSec <= 0 {
		t.Fatal("cycle time")
	}
	if n := len(res.Report.Alerts); n > 0 {
		t.Fatalf("clean bracket still has alerts:\n%s", describe(res))
	}
}

func TestCrashDemoCatchesMistakes(t *testing.T) {
	s := samples.Crash()
	res, err := sim.Run(s.Request)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"rapid_into_stock", "fixture_collision", "excessive_deflection"} {
		if !hasKind(res, kind) {
			t.Fatalf("crash demo missing %s\n%s", kind, describe(res))
		}
	}
	if res.Report.OK {
		t.Fatal("crash demo reported OK")
	}
	if res.Report.MaxDeflectionUM < 80 {
		t.Fatalf("deflection only %.1f µm", res.Report.MaxDeflectionUM)
	}
}

func TestFiveAxisIndexed(t *testing.T) {
	s := samples.FiveAxis()
	res, err := sim.Run(s.Request)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Report.OK {
		t.Fatalf("5-axis program flagged errors:\n%s", describe(res))
	}
	if res.Report.VolumeRemovedMM3 < 400 {
		t.Fatalf("5-axis removed only %.0f mm³", res.Report.VolumeRemovedMM3)
	}
	tilted := false
	for _, b := range res.Report.Blocks {
		if abs(b.A1) >= 45 || abs(b.B1) >= 45 {
			tilted = true
		}
	}
	if !tilted {
		t.Fatal("no indexed A/B move in the report")
	}
	if n := len(res.Report.Alerts); n > 0 {
		t.Fatalf("clean 5-axis program still has alerts:\n%s", describe(res))
	}
}

func hasKind(res *model.Result, kind string) bool {
	for _, a := range res.Report.Alerts {
		if a.Kind == kind {
			return true
		}
	}
	return false
}

func kinds(res *model.Result) []string {
	out := make([]string, len(res.Report.Alerts))
	for i, a := range res.Report.Alerts {
		out[i] = a.Kind
	}
	return out
}

func describe(res *model.Result) string {
	var b strings.Builder
	for _, a := range res.Report.Alerts {
		b.WriteString(a.Severity + " " + a.Kind + " line " + itoa(a.Line) + ": " + a.Message + "\n")
	}
	b.WriteString("volume " + ftoa(res.Report.VolumeRemovedMM3) + " defl " + ftoa(res.Report.MaxDeflectionUM) + "\n")
	return b.String()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var d [16]byte
	i := len(d)
	for n > 0 {
		i--
		d[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		d[i] = '-'
	}
	return string(d[i:])
}

func ftoa(v float64) string {
	return strings.TrimRight(strings.TrimRight(itoa(int(v)), " "), " ")
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
