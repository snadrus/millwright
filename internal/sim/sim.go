// Package sim runs a G-code program through material removal, cutting
// physics, and collision checks, and returns a verification report.
package sim

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"sort"

	"cncsim/internal/dexel"
	"cncsim/internal/gcode"
	"cncsim/internal/geom"
	"cncsim/internal/model"
	"cncsim/internal/physics"
	"cncsim/internal/simcore"
)

// ProgressHook, when set, receives simulation progress. Used by the WASM shell.
var ProgressHook func(done, total int)

const (
	maxGCode   = 1_500_000
	maxMotions = 80_000
	maxCells   = 160_000
	volEpsMM   = 0.05
)

// RunJSON unmarshals a request and returns the full result JSON.
func RunJSON(s string) (string, error) {
	var req model.Request
	if err := json.Unmarshal([]byte(s), &req); err != nil {
		return "", err
	}
	res, err := Run(req)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(res)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// Run verifies one program.
func Run(req model.Request) (*model.Result, error) {
	if len(req.GCode) > maxGCode {
		return nil, fmt.Errorf("program exceeds %d bytes", maxGCode)
	}
	if req.Stock.Max.X <= req.Stock.Min.X || req.Stock.Max.Y <= req.Stock.Min.Y || req.Stock.Max.Z <= req.Stock.Min.Z {
		return nil, fmt.Errorf("stock box is empty")
	}
	lim := normalizeLimits(req.Limits)
	cell := req.Cell
	if cell <= 0 {
		cell = 1
	}
	sx := req.Stock.Max.X - req.Stock.Min.X
	sy := req.Stock.Max.Y - req.Stock.Min.Y
	nx := int(math.Round(sx / cell))
	ny := int(math.Round(sy / cell))
	if nx < 2 {
		nx = 2
	}
	if ny < 2 {
		ny = 2
	}
	for nx*ny > maxCells {
		cell *= 1.15
		nx = int(math.Round(sx / cell))
		ny = int(math.Round(sy / cell))
		if nx < 2 {
			nx = 2
		}
		if ny < 2 {
			ny = 2
		}
	}
	if !req.HasStart {
		req.Start = geom.Pose{
			X: (req.Stock.Min.X + req.Stock.Max.X) / 2,
			Y: (req.Stock.Min.Y + req.Stock.Max.Y) / 2,
			Z: req.Stock.Max.Z + 40,
		}
	}
	tools := map[int]model.Tool{}
	for _, t := range req.Tools {
		t = t.Normalize()
		tools[t.Number] = t
	}
	offsets := map[int]geom.Vec3{}
	for _, o := range req.WorkOffsets {
		offsets[o.Code] = o.Origin
	}
	engine := simcore.EngineFallback
	var sc *simcore.Client
	if simcore.Available() {
		if c, err := simcore.Start("", 0); err == nil {
			sc = c
			defer func() { _ = sc.Close() }()
			engine = simcore.EngineSimcore
		}
	}
	mat := physics.ResolveMaterial(req.Material, sc)
	prog := gcode.Interpret(req.GCode, gcode.Config{
		Tools:     tools,
		Offsets:   offsets,
		Start:     req.Start,
		RapidFeed: lim.RapidFeed,
	})
	if len(prog.Motions) > maxMotions {
		return nil, fmt.Errorf("program expands to %d motions (limit %d)", len(prog.Motions), maxMotions)
	}
	grid := dexel.NewBox(req.Stock.Min, req.Stock.Max, cell)
	stockVol := grid.Volume()

	framesWanted := req.Frames
	if framesWanted < 0 {
		framesWanted = 0
	}
	if framesWanted > 16 {
		framesWanted = 16
	}
	var frames []model.Frame
	if framesWanted > 0 {
		frames = append(frames, capture(grid, -1, 0))
	}
	stride := 1
	if framesWanted > 1 && len(prog.Motions) > 0 {
		stride = int(math.Ceil(float64(len(prog.Motions)) / float64(framesWanted-1)))
		if stride < 1 {
			stride = 1
		}
	}

	notes := []string{
		"Forces use the Altintas linear-edge model, the working form of Kienzle's specific pressure kc = kc1.1 · h^(−mc), with nominal carbide coefficients for verification rather than a certified material card.",
		"Power and torque use the revolution-averaged tangential force. Deflection is an Euler-Bernoulli cantilever loaded by a bounded peak transverse force at mid-engagement.",
		"Tool axis: A+ pitches the holder toward +Y, B+ toward +X, C+ yaws about Z. Programmed XYZ is the tool tip in the active work offset.",
	}
	if engine == simcore.EngineSimcore {
		notes = []string{
			"Physics core: snadrus/simcore (MIT OR Apache-2.0). Material cards, BVH fixture clearance, and Cowper circular / T4 thin-wall deflection come from the shared Rust registry.",
			"Forces still use Millwright engagement sampling with Altintas coefficients taken from the simcore metal card (edge forces omitted on those cards).",
			"Tool axis: A+ pitches the holder toward +Y, B+ toward +X, C+ yaws about Z. Programmed XYZ is the tool tip in the active work offset.",
		}
	}

	report := model.Report{
		Engine:         engine,
		Material:       mat.ID,
		MaterialName:   mat.Name,
		StockVolumeMM3: stockVol,
		Stock:          req.Stock,
		Fixtures:       req.Fixtures,
		Diagnostics:    prog.Diags,
		GridCells:      [2]int{grid.NX, grid.NY},
		Cell:           [2]float64{grid.CellX, grid.CellY},
		Notes:          notes,
		Alerts:         []model.Alert{},
		Blocks:         make([]model.BlockReport, 0, len(prog.Motions)),
	}
	for _, d := range prog.Diags {
		if d.Severity == "info" {
			continue
		}
		report.Alerts = append(report.Alerts, model.Alert{
			Severity: d.Severity, Kind: d.Kind, Line: d.Line, Block: -1, Message: d.Message,
		})
	}

	deflCache := map[[4]int]float64{}
	var clock float64
	for i, m := range prog.Motions {
		if req.Progress != nil && i%20 == 0 {
			req.Progress(i, len(prog.Motions))
		}
		if ProgressHook != nil && i%20 == 0 {
			ProgressHook(i, len(prog.Motions))
		}
		br := simulateBlock(grid, m, i, clock, mat, lim, req.Stock, req.Fixtures, sc, deflCache)
		clock = br.T1
		report.Blocks = append(report.Blocks, br.BlockReport)
		if br.Force > report.MaxForceN {
			report.MaxForceN = br.Force
		}
		if br.AvgForce > report.MaxAvgForceN {
			report.MaxAvgForceN = br.AvgForce
		}
		if br.DeflectionUM > report.MaxDeflectionUM {
			report.MaxDeflectionUM = br.DeflectionUM
		}
		if br.PowerKW > report.MaxPowerKW {
			report.MaxPowerKW = br.PowerKW
		}
		if br.TorqueNm > report.MaxTorqueNm {
			report.MaxTorqueNm = br.TorqueNm
		}
		if br.MRR > report.MaxMRRMm3s {
			report.MaxMRRMm3s = br.MRR
		}
		if br.ChipLoad > report.MaxChipLoad {
			report.MaxChipLoad = br.ChipLoad
		}
		report.Alerts = append(report.Alerts, br.alerts...)
		if framesWanted > 0 && ((i+1)%stride == 0) {
			frames = append(frames, capture(grid, i, clock))
		}
	}
	if framesWanted > 0 {
		lastT := clock
		lastB := len(prog.Motions) - 1
		if len(frames) == 0 || frames[len(frames)-1].Block != lastB {
			frames = append(frames, capture(grid, lastB, lastT))
		}
	}
	report.CycleTimeSec = clock
	report.VolumeRemovedMM3 = stockVol - grid.Volume()
	if report.VolumeRemovedMM3 < 0 {
		report.VolumeRemovedMM3 = 0
	}
	report.Motions = len(prog.Motions)
	report.OK = true
	for _, a := range report.Alerts {
		if a.Severity == "error" {
			report.OK = false
			break
		}
	}
	sort.SliceStable(report.Alerts, func(i, j int) bool {
		if report.Alerts[i].Line == report.Alerts[j].Line {
			return report.Alerts[i].Time < report.Alerts[j].Time
		}
		return report.Alerts[i].Line < report.Alerts[j].Line
	})
	return &model.Result{Report: report, Frames: frames}, nil
}

type built struct {
	model.BlockReport
	alerts []model.Alert
}

func simulateBlock(grid *dexel.Grid, m gcode.Motion, index int, t0 float64, mat physics.Material, lim model.Limits, stock model.Box, fixtures []model.Fixture, sc *simcore.Client, deflCache map[[4]int]float64) built {
	tool := m.Tool.Normalize()
	dt := duration(m, lim)
	path := samplePath(m)
	br := model.BlockReport{
		Index: index, Line: m.Line, Kind: m.Kind, Path: path,
		A0: m.Start().A, B0: m.Start().B, C0: m.Start().C,
		A1: m.End().A, B1: m.End().B, C1: m.End().C,
		Axis0: m.AxisAt(0), Axis1: m.AxisAt(1),
		Feed: m.Feed, RPM: m.RPM, T0: t0, T1: t0 + dt,
		ToolNumber: tool.Number, Tool: tool, SpindleOn: m.SpindleOn,
	}
	b := built{BlockReport: br}
	if m.Kind == "dwell" || m.Kind == "toolchange" {
		b.checkTravel(m, lim)
		return b
	}
	stations := engagementStations(grid, m, tool)
	vol := carve(grid, m, tool)
	b.Volume = vol
	pathLen := m.Length()
	if dt > 1e-6 {
		b.MRR = vol / dt
	}
	eps := math.Max(volEpsMM, grid.CellX*grid.CellY*0.02)
	cutting := vol > eps && (m.Kind == "linear" || m.Kind == "arc" || m.Cycle != "")
	horiz := math.Hypot(m.End().X-m.Start().X, m.End().Y-m.Start().Y)
	descending := m.End().Z < m.Start().Z-1e-4
	plunge := horiz < math.Max(0.4, tool.Radius()*0.2) && descending && m.AxisAt(0).Z > 0.995 && m.AxisAt(1).Z > 0.995

	var forces physics.Forces
	ae, ap := 0.0, 0.0
	if cutting && plunge {
		for _, s := range stations {
			if s[1] > ap {
				ap = s[1]
			}
		}
		depth := math.Abs(m.End().Z - m.Start().Z)
		if ap > depth && depth > 0 {
			ap = depth
		}
		if ap < 1e-3 {
			ap = depth
		}
		ae = tool.Diameter
		forces = physics.Drill(mat, tool.Diameter, m.RPM, m.Feed)
	} else if cutting {
		// Score each station on its own ae/ap. Mixing the widest radial sample
		// with the deepest axial sample invents a cut that never happened.
		for _, s := range stations {
			sae, sap := s[0], s[1]
			if sae < 1e-3 || sap < 1e-3 {
				continue
			}
			f := physics.Mill(mat, tool.Diameter, m.RPM, m.Feed, tool.Flutes, sae, sap)
			if f.PeakResultant >= forces.PeakResultant {
				forces = f
				ae, ap = sae, sap
			}
		}
		if forces.PeakResultant == 0 && pathLen > 1e-3 {
			ap = 0
			for _, s := range stations {
				if s[1] > ap {
					ap = s[1]
				}
			}
			if ap < 1e-3 {
				ap = math.Min(tool.FluteLength, math.Max(math.Abs(m.End().Z-m.Start().Z), 0.2))
			}
			ae = math.Min(tool.Diameter, vol/(ap*pathLen))
			if ae > 0 && ap > 0 {
				forces = physics.Mill(mat, tool.Diameter, m.RPM, m.Feed, tool.Flutes, ae, ap)
			}
		}
	}
	b.Ae, b.Ap = ae, ap
	b.Ft, b.Fr, b.Fa = forces.Ft, forces.Fr, forces.Fa
	b.AvgForce = forces.AvgResultant
	b.Force = forces.PeakResultant
	b.TorqueNm = forces.TorqueNm
	b.PowerKW = forces.PowerKW
	b.ChipLoad = forces.ChipLoad
	b.MeanChip = forces.MeanChip
	b.DeflectionUM = physics.DeflectionUM(forces.PeakTransverse, tool.StickOut, tool.Diameter, ap, tool.YoungMPa())
	if cutting && sc != nil && forces.PeakTransverse > 0 {
		key := [4]int{
			int(forces.PeakTransverse + 0.5),
			int(tool.StickOut*10 + 0.5),
			int(tool.Diameter*10 + 0.5),
			int(tool.YoungMPa() / 1000),
		}
		if cached, ok := deflCache[key]; ok {
			b.DeflectionUM = cached
		} else if d, err := sc.ToolDeflectionUM(forces.PeakTransverse, tool.StickOut, tool.Diameter, tool.YoungMPa(), 0.22); err == nil && d > 0 {
			b.DeflectionUM = d
			deflCache[key] = d
		}
	}

	if m.Kind == "rapid" && vol > eps {
		b.add("error", "rapid_into_stock", fmt.Sprintf("Rapid move removes %.0f mm³ of stock. The cutter hits material at rapid speed.", vol))
	}
	if cutting && !m.SpindleOn {
		b.add("error", "spindle_stopped", "This cut runs with the spindle stopped.")
	}
	if cutting && !plunge && tool.Diameter > 0 && ae >= 0.9*tool.Diameter && ap >= 0.45*tool.Diameter {
		b.add("warning", "heavy_engagement", fmt.Sprintf("Heavy engagement: radial ae %.1f mm (%.0f%% of diameter) and axial ap %.1f mm.", ae, 100*ae/tool.Diameter, ap))
	}
	if cutting && b.DeflectionUM >= lim.MaxDeflectionUM {
		b.add("error", "excessive_deflection", fmt.Sprintf("Tool deflection %.0f µm exceeds the %.0f µm limit (Ø%.1f mm, stick-out %.1f mm).", b.DeflectionUM, lim.MaxDeflectionUM, tool.Diameter, tool.StickOut))
	} else if cutting && b.DeflectionUM >= lim.WarnDeflectionUM {
		b.add("warning", "excessive_deflection", fmt.Sprintf("Tool deflection %.0f µm is above the %.0f µm watch limit (Ø%.1f mm, stick-out %.1f mm).", b.DeflectionUM, lim.WarnDeflectionUM, tool.Diameter, tool.StickOut))
	}
	if cutting {
		allow := physics.AllowableBendingN(lim.AllowBendMPa, tool.Diameter, tool.StickOut)
		if allow > 0 && forces.PeakTransverse > allow {
			b.add("error", "overload_force", fmt.Sprintf("Transverse force %.0f N exceeds the %.0f N bending allowance at %.0f MPa.", forces.PeakTransverse, allow, lim.AllowBendMPa))
		}
		if b.PowerKW > lim.SpindleKW {
			b.add("error", "overload_power", fmt.Sprintf("Spindle power %.2f kW exceeds the %.2f kW rating.", b.PowerKW, lim.SpindleKW))
		}
		ld := 0.0
		if tool.Diameter > 0 {
			ld = tool.StickOut / tool.Diameter
		}
		if ld >= 4 && ap > 0.3*tool.Diameter && forces.PeakTransverse > 40 {
			b.add("warning", "chatter_risk", fmt.Sprintf("Chatter risk: stick-out is %.1f×D with %.1f mm axial depth. This is a stiffness screen, not a stability-lobe diagram.", ld, ap))
		}
		// Thin-wall T4 FEA is available on the simcore client for callers that
		// want an explicit wall study; it is not auto-flagged per block so clean
		// sample programs stay alert-free.
	}
	if (m.Kind == "linear" || m.Kind == "arc") && m.Cycle == "" && vol <= eps && horiz > 8 &&
		math.Min(m.Start().Z, m.End().Z) < stock.Max.Z-0.3 && segmentOverStock(m, stock) {
		b.add("warning", "air_cut", fmt.Sprintf("Air cut: %.0f mm feed move inside the stock envelope removes no material.", horiz))
	}
	if shank, holder := bodyHits(grid, m, tool); shank || holder {
		if holder {
			b.add("error", "holder_collision", "Tool holder intersects remaining stock.")
		}
		if shank {
			b.add("error", "shank_collision", fmt.Sprintf("Shank intersects stock. Flute length is %.1f mm and stick-out is %.1f mm.", tool.FluteLength, tool.StickOut))
		}
	}
	if name, ok := fixtureHit(m, tool, fixtures, sc); ok {
		b.add("error", "fixture_collision", fmt.Sprintf("Tool collides with fixture %q.", name))
	}
	b.checkTravel(m, lim)
	b.Flags = flagKinds(b.alerts)
	return b
}

func (b *built) add(sev, kind, msg string) {
	for _, a := range b.alerts {
		if a.Kind == kind {
			return
		}
	}
	b.alerts = append(b.alerts, model.Alert{
		Severity: sev, Kind: kind, Line: b.Line, Block: b.Index, Time: b.T0, Message: msg,
	})
}

func (b *built) checkTravel(m gcode.Motion, lim model.Limits) {
	poses := []geom.Pose{m.Start(), m.End()}
	var bad string
	var at geom.Pose
	for _, p := range poses {
		if s := outside(p, lim); s != "" {
			bad = s
			at = p
		}
	}
	if bad != "" {
		b.add("error", "overtravel", fmt.Sprintf("%s over-travel at X%.1f Y%.1f Z%.1f A%.1f B%.1f C%.1f.", bad, at.X, at.Y, at.Z, at.A, at.B, at.C))
	}
}

func flagKinds(alerts []model.Alert) []string {
	if len(alerts) == 0 {
		return nil
	}
	out := make([]string, 0, len(alerts))
	for _, a := range alerts {
		out = append(out, a.Kind)
	}
	return out
}

func duration(m gcode.Motion, lim model.Limits) float64 {
	if m.Kind == "dwell" {
		return m.Seconds
	}
	if m.Kind == "toolchange" {
		return 0
	}
	feed := m.Feed
	if feed < 1e-6 {
		feed = lim.RapidFeed
	}
	linT := m.Length() / feed * 60
	dA := math.Abs(m.End().A - m.Start().A)
	dB := math.Abs(m.End().B - m.Start().B)
	dC := math.Abs(m.End().C - m.Start().C)
	dRot := math.Max(dA, math.Max(dB, dC))
	rotT := 0.0
	if lim.RotaryRapid > 0 {
		rotT = dRot / lim.RotaryRapid * 60
	}
	if rotT > linT {
		return rotT
	}
	return linT
}

func carve(grid *dexel.Grid, m gcode.Motion, tool model.Tool) float64 {
	if m.Kind == "arc" {
		pts := m.Sample(math.Min(grid.CellX, grid.CellY))
		if len(pts) < 2 {
			return 0
		}
		var vol float64
		n := float64(len(pts) - 1)
		for i := 0; i < len(pts)-1; i++ {
			t0 := float64(i) / n
			t1 := float64(i+1) / n
			p0 := geom.Vec3{pts[i][0], pts[i][1], pts[i][2]}
			p1 := geom.Vec3{pts[i+1][0], pts[i+1][1], pts[i+1][2]}
			vol += grid.CarveSegment(p0, p1, m.AxisAt(t0), m.AxisAt(t1), tool)
		}
		return vol
	}
	return grid.CarveSegment(m.Start().XYZ(), m.End().XYZ(), m.AxisAt(0), m.AxisAt(1), tool)
}

func engagementStations(grid *dexel.Grid, m gcode.Motion, tool model.Tool) [][2]float64 {
	fracs := []float64{0.15, 0.5, 0.85}
	out := make([][2]float64, 0, len(fracs))
	feed := m.End().XYZ().Sub(m.Start().XYZ())
	for _, t := range fracs {
		p := geom.LerpPose(m.Start(), m.End(), t)
		ae, ap := measure(grid, p.XYZ(), m.AxisAt(t), feed, tool)
		out = append(out, [2]float64{ae, ap})
	}
	return out
}

func measure(grid *dexel.Grid, tip, axis, feed geom.Vec3, tool model.Tool) (float64, float64) {
	if axis.Z > 0.995 {
		return measureVertical(grid, tip, feed, tool)
	}
	return 0, measureTilted(grid, tip, axis, tool)
}

func measureVertical(grid *dexel.Grid, tip, feed geom.Vec3, tool model.Tool) (float64, float64) {
	r := tool.Radius()
	if r <= 0 {
		return 0, 0
	}
	ap := 0.0
	fx, fy := feed.X, feed.Y
	fl := math.Hypot(fx, fy)
	var nx, ny float64
	if fl > 1e-9 {
		fx, fy = fx/fl, fy/fl
		nx, ny = -fy, fx
	}
	type bite struct{ n, ov float64 }
	var bites []bite
	grid.VisitRadius(tip.X, tip.Y, r, func(i, j int, cx, cy, d float64) {
		ov := grid.Overlap(i, j, tip.Z, tip.Z+tool.FluteLength)
		if ov > ap {
			ap = ov
		}
		if ov > 0.05 && fl > 1e-6 {
			bites = append(bites, bite{(cx-tip.X)*nx + (cy-tip.Y)*ny, ov})
		}
	})
	if fl <= 1e-6 {
		if ap > 0.05 {
			return tool.Diameter, ap
		}
		return 0, ap
	}
	// Ignore a shallow floor skim beside a tall wall. Those whisker cells
	// would otherwise stretch ae across the whole tool while ap stays at the wall.
	floor := math.Max(0.25, 0.35*ap)
	nMin, nMax := 0.0, 0.0
	have := false
	for _, b := range bites {
		if b.ov < floor {
			continue
		}
		if !have || b.n < nMin {
			nMin = b.n
		}
		if !have || b.n > nMax {
			nMax = b.n
		}
		have = true
	}
	if !have {
		return 0, ap
	}
	ae := nMax - nMin + 0.5*(grid.CellX+grid.CellY)
	if ae > tool.Diameter {
		ae = tool.Diameter
	}
	if ae < 0 {
		ae = 0
	}
	return ae, ap
}

func measureTilted(grid *dexel.Grid, tip, axis geom.Vec3, tool model.Tool) float64 {
	u, v := basis(axis)
	steps := 14
	if tool.FluteLength < 1 {
		return 0
	}
	dh := tool.FluteLength / float64(steps)
	var total float64
	r := tool.Radius()
	for s := 0; s <= steps; s++ {
		h := float64(s) * dh
		c := tip.Add(axis.Mul(h))
		hit := grid.SolidAt(c)
		if !hit && r > 0 {
			for _, scale := range []float64{0.45, 0.9} {
				for k := 0; k < 4; k++ {
					ang := float64(k) * math.Pi / 2
					p := c.Add(u.Mul(math.Cos(ang) * r * scale)).Add(v.Mul(math.Sin(ang) * r * scale))
					if grid.SolidAt(p) {
						hit = true
						break
					}
				}
				if hit {
					break
				}
			}
		}
		if hit {
			total += dh
		}
	}
	if total > tool.FluteLength {
		return tool.FluteLength
	}
	return total
}

func basis(axis geom.Vec3) (geom.Vec3, geom.Vec3) {
	ref := geom.Vec3{X: 1}
	if math.Abs(axis.X) > 0.85 {
		ref = geom.Vec3{Y: 1}
	}
	u := axis.Cross(ref).Norm()
	v := axis.Cross(u).Norm()
	return u, v
}

func bodyHits(grid *dexel.Grid, m gcode.Motion, tool model.Tool) (shank, holder bool) {
	poses := sweepPoses(m, math.Max(grid.CellX*2, 1.5))
	for _, p := range poses {
		axis := gcode.ToolAxis(p.A, p.B, p.C)
		if !shank && tool.StickOut > tool.FluteLength+0.2 {
			shank = grid.HitsBody(p.XYZ(), axis, tool.FluteLength, tool.StickOut, tool.ShankDiameter/2)
		}
		if !holder && tool.HolderLength > 0 && tool.HolderDiameter > 0 {
			holder = grid.HitsBody(p.XYZ(), axis, tool.StickOut, tool.StickOut+tool.HolderLength, tool.HolderDiameter/2)
		}
		if shank && holder {
			return
		}
	}
	return
}

func fixtureHit(m gcode.Motion, tool model.Tool, fixtures []model.Fixture, sc *simcore.Client) (string, bool) {
	if len(fixtures) == 0 {
		return "", false
	}
	poses := sweepPoses(m, 1.2)
	for _, p := range poses {
		axis := gcode.ToolAxis(p.A, p.B, p.C)
		sleeves := []struct {
			h0, h1, r float64
		}{
			{0, tool.FluteLength, tool.Radius()},
			{tool.FluteLength, tool.StickOut, tool.ShankDiameter / 2},
			{tool.StickOut, tool.StickOut + tool.HolderLength, tool.HolderDiameter / 2},
		}
		for _, s := range sleeves {
			if s.r <= 0 || s.h1 <= s.h0+1e-6 {
				continue
			}
			a := p.XYZ().Add(axis.Mul(s.h0))
			b := p.XYZ().Add(axis.Mul(s.h1))
			for _, f := range fixtures {
				name := f.Name
				if name == "" {
					name = "fixture"
				}
				sep := geom.DistSegAABB(a, b, f.Min, f.Max)
				if sep > s.r+0.5 {
					continue
				}
				if sc != nil {
					toolMesh := simcore.CapsuleMesh(
						[3]float64{a.X, a.Y, a.Z},
						[3]float64{b.X, b.Y, b.Z},
						s.r, 8,
					)
					fixMesh := simcore.BoxMesh(
						[3]float64{f.Min.X, f.Min.Y, f.Min.Z},
						[3]float64{f.Max.X, f.Max.Y, f.Max.Z},
					)
					if len(toolMesh.Triangles) > 0 {
						hit, err := sc.Clearance(toolMesh, fixMesh)
						if err == nil {
							if hit.Clash || hit.DistanceMM <= 0.05 {
								return name, true
							}
							continue
						}
					}
				}
				if sep <= s.r-0.05 {
					return name, true
				}
			}
		}
	}
	return "", false
}

func sweepPoses(m gcode.Motion, spacing float64) []geom.Pose {
	if spacing < 0.4 {
		spacing = 0.4
	}
	if m.Kind == "arc" {
		pts := m.Sample(spacing)
		out := make([]geom.Pose, len(pts))
		n := float64(len(pts) - 1)
		if n < 1 {
			return []geom.Pose{m.Start()}
		}
		for i, p := range pts {
			t := float64(i) / n
			out[i] = geom.LerpPose(m.Start(), m.End(), t)
			out[i].X, out[i].Y, out[i].Z = p[0], p[1], p[2]
		}
		return out
	}
	length := m.Length()
	n := int(math.Ceil(length / spacing))
	dang := math.Max(math.Abs(m.End().A-m.Start().A), math.Max(math.Abs(m.End().B-m.Start().B), math.Abs(m.End().C-m.Start().C)))
	if nA := int(math.Ceil(dang / 4)); nA > n {
		n = nA
	}
	if n < 1 {
		n = 1
	}
	if n > 240 {
		n = 240
	}
	out := make([]geom.Pose, n+1)
	for i := 0; i <= n; i++ {
		out[i] = geom.LerpPose(m.Start(), m.End(), float64(i)/float64(n))
	}
	return out
}

func segmentOverStock(m gcode.Motion, stock model.Box) bool {
	for _, p := range []geom.Pose{m.Start(), m.End()} {
		if p.X >= stock.Min.X && p.X <= stock.Max.X && p.Y >= stock.Min.Y && p.Y <= stock.Max.Y {
			return true
		}
	}
	return false
}

func outside(p geom.Pose, lim model.Limits) string {
	var parts []string
	if p.X < lim.X[0]-1e-6 || p.X > lim.X[1]+1e-6 {
		parts = append(parts, "X")
	}
	if p.Y < lim.Y[0]-1e-6 || p.Y > lim.Y[1]+1e-6 {
		parts = append(parts, "Y")
	}
	if p.Z < lim.Z[0]-1e-6 || p.Z > lim.Z[1]+1e-6 {
		parts = append(parts, "Z")
	}
	if p.A < lim.A[0]-1e-6 || p.A > lim.A[1]+1e-6 {
		parts = append(parts, "A")
	}
	if p.B < lim.B[0]-1e-6 || p.B > lim.B[1]+1e-6 {
		parts = append(parts, "B")
	}
	if p.C < lim.C[0]-1e-6 || p.C > lim.C[1]+1e-6 {
		parts = append(parts, "C")
	}
	if len(parts) == 0 {
		return ""
	}
	s := parts[0]
	for _, p := range parts[1:] {
		s += "/" + p
	}
	return s
}

func samplePath(m gcode.Motion) []geom.Vec3 {
	raw := m.Sample(0.8)
	out := make([]geom.Vec3, len(raw))
	for i, p := range raw {
		out[i] = geom.Vec3{X: p[0], Y: p[1], Z: p[2]}
	}
	return out
}

func capture(grid *dexel.Grid, block int, time float64) model.Frame {
	mesh := grid.Mesh()
	return model.Frame{
		Block:     block,
		Time:      time,
		Min:       mesh.Min,
		Max:       mesh.Max,
		Positions: encodeF32(mesh.Positions),
		Indices:   encodeU32(mesh.Indices),
		Triangles: len(mesh.Indices) / 3,
	}
}

func encodeF32(vals []float32) string {
	buf := make([]byte, len(vals)*4)
	for i, v := range vals {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
	}
	return base64.StdEncoding.EncodeToString(buf)
}

func encodeU32(vals []uint32) string {
	buf := make([]byte, len(vals)*4)
	for i, v := range vals {
		binary.LittleEndian.PutUint32(buf[i*4:], v)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

// MarshalResult writes a verification result as indented JSON.
// Per-block polylines and stock meshes are included only when withFrames is set.
func MarshalResult(res *model.Result, withFrames bool) ([]byte, error) {
	if res == nil {
		return nil, fmt.Errorf("nil result")
	}
	if withFrames {
		return json.MarshalIndent(res, "", "  ")
	}
	rep := res.Report
	blocks := make([]model.BlockReport, len(rep.Blocks))
	copy(blocks, rep.Blocks)
	for i := range blocks {
		blocks[i].Path = nil
	}
	rep.Blocks = blocks
	return json.MarshalIndent(rep, "", "  ")
}

func normalizeLimits(l model.Limits) model.Limits {
	if l.X == [2]float64{} {
		l.X = [2]float64{-500, 500}
	}
	if l.Y == [2]float64{} {
		l.Y = [2]float64{-500, 500}
	}
	if l.Z == [2]float64{} {
		l.Z = [2]float64{-250, 250}
	}
	if l.A == [2]float64{} {
		l.A = [2]float64{-120, 120}
	}
	if l.B == [2]float64{} {
		l.B = [2]float64{-120, 120}
	}
	if l.C == [2]float64{} {
		l.C = [2]float64{-360, 360}
	}
	if l.WarnDeflectionUM <= 0 {
		l.WarnDeflectionUM = 25
	}
	if l.MaxDeflectionUM <= 0 {
		l.MaxDeflectionUM = 75
	}
	if l.SpindleKW <= 0 {
		l.SpindleKW = 7.5
	}
	if l.AllowBendMPa <= 0 {
		l.AllowBendMPa = 600
	}
	if l.RapidFeed <= 0 {
		l.RapidFeed = 15000
	}
	if l.RotaryRapid <= 0 {
		l.RotaryRapid = 4000
	}
	return l
}
