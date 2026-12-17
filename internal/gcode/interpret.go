package gcode

import (
	"fmt"
	"math"

	"cncsim/internal/geom"
	"cncsim/internal/model"
)

// Config is the machine context an interpreter needs.
type Config struct {
	Tools     map[int]model.Tool
	Offsets   map[int]geom.Vec3
	Start     geom.Pose
	RapidFeed float64
}

// Program is an expanded toolpath plus parser diagnostics.
type Program struct {
	Motions []Motion
	Diags   []model.Diagnostic
}

type collected struct {
	g, m                         []float64
	x, y, z, a, b, c             float64
	i, j, k, r, f, s, p, q, h, d float64
	t                            float64
	hasX, hasY, hasZ             bool
	hasA, hasB, hasC             bool
	hasI, hasJ, hasK, hasR       bool
	hasF, hasS, hasP, hasQ       bool
	hasH, hasD, hasT             bool
}

func collect(words []Word) collected {
	var c collected
	for _, w := range words {
		v := w.Value
		switch w.Letter {
		case 'G':
			c.g = append(c.g, v)
		case 'M':
			c.m = append(c.m, v)
		case 'X':
			c.x, c.hasX = v, true
		case 'Y':
			c.y, c.hasY = v, true
		case 'Z':
			c.z, c.hasZ = v, true
		case 'A':
			c.a, c.hasA = v, true
		case 'B':
			c.b, c.hasB = v, true
		case 'C':
			c.c, c.hasC = v, true
		case 'I':
			c.i, c.hasI = v, true
		case 'J':
			c.j, c.hasJ = v, true
		case 'K':
			c.k, c.hasK = v, true
		case 'R':
			c.r, c.hasR = v, true
		case 'F':
			c.f, c.hasF = v, true
		case 'S':
			c.s, c.hasS = v, true
		case 'P':
			c.p, c.hasP = v, true
		case 'Q':
			c.q, c.hasQ = v, true
		case 'T':
			c.t, c.hasT = v, true
		case 'H':
			c.h, c.hasH = v, true
		case 'D':
			c.d, c.hasD = v, true
		}
	}
	return c
}

type state struct {
	cfg              Config
	pos              pose
	prog             vec
	wcs              int
	metric           bool
	abs              bool
	plane            int
	motion           float64
	inCycle          bool
	retractInitial   bool
	feed             float64
	rpm              float64
	spindleOn        bool
	spindleCW        bool
	staged           int
	tool             model.Tool
	initialZ         float64
	holeZ            float64
	rPlane           float64
	qPeck            float64
	rInc             float64
	zInc             float64
	haveHole         bool
	haveR            bool
	warnedComp       bool
	warnedTCP        bool
	warnedFeedRev    bool
	warnedG28        bool
	defaultToolNoted bool
	diags            []model.Diagnostic
}

// Interpret expands a program into workpiece-frame motions.
// Coordinates in the returned motions are millimetres. G20 input is scaled.
// G54–G59 origins in cfg.Offsets are already millimetres.
func Interpret(src string, cfg Config) Program {
	if cfg.RapidFeed <= 0 {
		cfg.RapidFeed = 15000
	}
	if cfg.Tools == nil {
		cfg.Tools = map[int]model.Tool{}
	}
	st := &state{
		cfg:            cfg,
		pos:            poseFromGeom(cfg.Start),
		wcs:            54,
		metric:         true,
		abs:            true,
		plane:          17,
		motion:         0,
		retractInitial: true,
		spindleCW:      true,
		staged:         1,
	}
	st.prog = vec{
		X: st.pos.X - st.offset().X,
		Y: st.pos.Y - st.offset().Y,
		Z: st.pos.Z - st.offset().Z,
	}
	st.tool = st.lookup(0)
	var motions []Motion
	for _, b := range Parse(src) {
		st.exec(b, &motions)
	}
	return Program{Motions: motions, Diags: st.diags}
}

func (st *state) exec(b Block, motions *[]Motion) {
	c := collect(b.Words)
	dwell := false
	for _, g := range c.g {
		switch {
		case isG(g, 20):
			st.metric = false
		case isG(g, 21):
			st.metric = true
		case isG(g, 90):
			st.abs = true
		case isG(g, 91):
			st.abs = false
		case isG(g, 17):
			st.plane = 17
		case isG(g, 18):
			st.plane = 18
		case isG(g, 19):
			st.plane = 19
		case isG(g, 98):
			st.retractInitial = true
		case isG(g, 99):
			st.retractInitial = false
		case g >= 53.5 && g <= 59.5 && math.Abs(g-math.Round(g)) < 1e-3 && g >= 54:
			st.setWCS(int(math.Round(g)))
		case isG(g, 40):
		case isG(g, 41), isG(g, 42):
			if !st.warnedComp {
				st.warnedComp = true
				st.warn(b.Line, "cutter_comp", "G41/G42 cutter compensation is not applied; post the program in tool-center coordinates")
			}
		case isG(g, 43), isG(g, 43.4), isG(g, 49):
			if !st.warnedTCP {
				st.warnedTCP = true
				st.note(b.Line, "tcp", "coordinates are the tool tip in the active work offset (TCP)")
			}
		case isG(g, 95):
			if !st.warnedFeedRev {
				st.warnedFeedRev = true
				st.warn(b.Line, "feed_per_rev", "G95 feed per revolution is treated as feed per minute")
			}
		case isG(g, 4):
			dwell = true
		case isG(g, 28):
			if !st.warnedG28 {
				st.warnedG28 = true
				st.warn(b.Line, "g28", "G28 visits the intermediate point only; the machine-home leg is not simulated")
			}
		}
	}
	scale := 1.0
	if !st.metric {
		scale = 25.4
	}
	if c.hasF {
		st.feed = c.f * scale
	}
	if c.hasS {
		st.rpm = c.s
	}
	if c.hasT {
		st.staged = int(math.Round(c.t))
	}
	if c.hasQ {
		st.qPeck = math.Abs(c.q * scale)
	}
	for _, m := range c.m {
		switch int(math.Round(m)) {
		case 3:
			st.spindleOn, st.spindleCW = true, true
		case 4:
			st.spindleOn, st.spindleCW = true, false
		case 5:
			st.spindleOn = false
		case 6:
			st.tool = st.lookup(st.staged)
			st.marker(motions, b.Line, "toolchange")
		}
	}

	if dwell {
		sec := 0.0
		if c.hasP {
			sec = c.p / 1000
		}
		if c.hasX {
			// Fanuc G04 X is seconds in either unit system.
			sec = c.x
			if !st.metric {
				// Still seconds, not inches. G04 X2. is two seconds.
				sec = c.x
			}
		}
		if sec < 0 {
			sec = 0
		}
		m := st.snapshot(b.Line, "dwell")
		m.Seconds = sec
		m.From, m.To = st.pos, st.pos
		*motions = append(*motions, m)
		return
	}

	if hasG(c.g, 28) {
		saved := st.motion
		st.inCycle = false
		st.motion = 0
		st.contour(c, scale, b.Line, motions)
		st.motion = saved
		return
	}

	saw := false
	for _, g := range c.g {
		switch {
		case isG(g, 0), isG(g, 1), isG(g, 2), isG(g, 3), isG(g, 80):
			st.inCycle = false
			st.motion = g
			saw = true
		case isG(g, 81), isG(g, 83):
			if !isG(st.motion, g) {
				st.inCycle = false
			}
			st.motion = g
			saw = true
		}
	}

	switch {
	case isG(st.motion, 81), isG(st.motion, 83):
		trigger := saw || c.hasX || c.hasY || c.hasZ || c.hasR || c.hasQ
		if !trigger {
			return
		}
		st.cycle(c, scale, b.Line, motions)
	case isG(st.motion, 80):
		return
	default:
		moved := c.hasX || c.hasY || c.hasZ || c.hasA || c.hasB || c.hasC
		arcWords := (isG(st.motion, 2) || isG(st.motion, 3)) && (c.hasI || c.hasJ || c.hasK || c.hasR)
		if !moved && !arcWords {
			return
		}
		if isG(st.motion, 28) {
			st.motion = 0
		}
		st.contour(c, scale, b.Line, motions)
	}
}

func (st *state) cycle(c collected, scale float64, line int, motions *[]Motion) {
	if !st.inCycle {
		st.initialZ = st.pos.Z
		st.inCycle = true
	}
	off := st.offset()
	targetX, targetY := st.pos.X, st.pos.Y
	if st.abs {
		if c.hasX {
			st.prog.X = c.x * scale
			targetX = st.prog.X + off.X
		}
		if c.hasY {
			st.prog.Y = c.y * scale
			targetY = st.prog.Y + off.Y
		}
		if c.hasZ {
			st.holeZ = c.z*scale + off.Z
			st.haveHole = true
		}
		if c.hasR {
			st.rPlane = c.r*scale + off.Z
			st.haveR = true
		}
	} else {
		if c.hasX {
			targetX = st.pos.X + c.x*scale
			st.prog.X += c.x * scale
		}
		if c.hasY {
			targetY = st.pos.Y + c.y*scale
			st.prog.Y += c.y * scale
		}
		if c.hasR {
			st.rInc = c.r * scale
			st.haveR = true
		}
		if c.hasZ {
			st.zInc = c.z * scale
			st.haveHole = true
		}
		st.rPlane = st.initialZ + st.rInc
		st.holeZ = st.rPlane + st.zInc
	}
	if !st.haveHole || !st.haveR {
		st.warn(line, "cycle", "canned cycle needs both R and Z before it can drill")
		return
	}
	st.applyRotary(c)
	cycleName := "G81"
	if isG(st.motion, 83) {
		cycleName = "G83"
	}
	// Rapid in XY on the current Z, then down to the R plane.
	if math.Hypot(targetX-st.pos.X, targetY-st.pos.Y) > 1e-9 {
		st.emit(motions, line, "rapid", pose{X: targetX, Y: targetY, Z: st.pos.Z, A: st.pos.A, B: st.pos.B, C: st.pos.C}, st.cfg.RapidFeed, cycleName)
	} else {
		st.pos.X, st.pos.Y = targetX, targetY
	}
	if math.Abs(st.rPlane-st.pos.Z) > 1e-9 {
		st.emit(motions, line, "rapid", pose{X: targetX, Y: targetY, Z: st.rPlane, A: st.pos.A, B: st.pos.B, C: st.pos.C}, st.cfg.RapidFeed, cycleName)
	}
	feed := st.cuttingFeed(line)
	if isG(st.motion, 83) && st.qPeck > 1e-6 {
		st.peck(motions, line, targetX, targetY, feed, cycleName)
	} else {
		st.emit(motions, line, "linear", pose{X: targetX, Y: targetY, Z: st.holeZ, A: st.pos.A, B: st.pos.B, C: st.pos.C}, feed, cycleName)
	}
	ret := st.rPlane
	if st.retractInitial {
		ret = st.initialZ
	}
	if math.Abs(ret-st.pos.Z) > 1e-9 {
		st.emit(motions, line, "rapid", pose{X: targetX, Y: targetY, Z: ret, A: st.pos.A, B: st.pos.B, C: st.pos.C}, st.cfg.RapidFeed, cycleName)
	}
	st.prog.X = st.pos.X - off.X
	st.prog.Y = st.pos.Y - off.Y
	st.prog.Z = st.pos.Z - off.Z
}

func (st *state) peck(motions *[]Motion, line int, x, y, feed float64, cycleName string) {
	const clearance = 0.5
	dir := -1.0
	if st.holeZ > st.rPlane {
		dir = 1
	}
	z := st.rPlane
	q := st.qPeck
	for n := 0; n < 10000; n++ {
		next := z + dir*q
		if dir < 0 && next < st.holeZ {
			next = st.holeZ
		}
		if dir > 0 && next > st.holeZ {
			next = st.holeZ
		}
		st.emit(motions, line, "linear", pose{X: x, Y: y, Z: next, A: st.pos.A, B: st.pos.B, C: st.pos.C}, feed, cycleName)
		if math.Abs(next-st.holeZ) <= 1e-6 {
			return
		}
		st.emit(motions, line, "rapid", pose{X: x, Y: y, Z: st.rPlane, A: st.pos.A, B: st.pos.B, C: st.pos.C}, st.cfg.RapidFeed, cycleName)
		approach := next - dir*clearance
		if (dir < 0 && approach < st.rPlane) || (dir > 0 && approach > st.rPlane) {
			st.emit(motions, line, "rapid", pose{X: x, Y: y, Z: approach, A: st.pos.A, B: st.pos.B, C: st.pos.C}, st.cfg.RapidFeed, cycleName)
		}
		z = next
	}
	st.warn(line, "cycle", "peck cycle exceeded 10000 pecks")
}

func (st *state) contour(c collected, scale float64, line int, motions *[]Motion) {
	target := st.pos
	off := st.offset()
	if c.hasX {
		if st.abs {
			st.prog.X = c.x * scale
		} else {
			st.prog.X += c.x * scale
		}
		target.X = st.prog.X + off.X
	}
	if c.hasY {
		if st.abs {
			st.prog.Y = c.y * scale
		} else {
			st.prog.Y += c.y * scale
		}
		target.Y = st.prog.Y + off.Y
	}
	if c.hasZ {
		if st.abs {
			st.prog.Z = c.z * scale
		} else {
			st.prog.Z += c.z * scale
		}
		target.Z = st.prog.Z + off.Z
	}
	if c.hasA {
		if st.abs {
			target.A = c.a
		} else {
			target.A = st.pos.A + c.a
		}
	}
	if c.hasB {
		if st.abs {
			target.B = c.b
		} else {
			target.B = st.pos.B + c.b
		}
	}
	if c.hasC {
		if st.abs {
			target.C = c.c
		} else {
			target.C = st.pos.C + c.c
		}
	}
	kind := "rapid"
	feed := st.cfg.RapidFeed
	switch {
	case isG(st.motion, 1):
		kind = "linear"
		feed = st.cuttingFeed(line)
	case isG(st.motion, 2), isG(st.motion, 3):
		kind = "arc"
		feed = st.cuttingFeed(line)
	}
	if kind == "arc" {
		if err := st.emitArc(motions, line, target, c, scale, feed); err != nil {
			st.warn(line, "arc_error", err.Error())
			st.emit(motions, line, "linear", target, feed, "")
		}
		return
	}
	if samePose(st.pos, target) {
		st.pos = target
		return
	}
	st.emit(motions, line, kind, target, feed, "")
}

func (st *state) emitArc(motions *[]Motion, line int, target pose, c collected, scale, feed float64) error {
	cw := isG(st.motion, 2)
	start := vecToGeom(xyz(st.pos))
	end := vecToGeom(xyz(target))
	var center geom.Vec3
	if c.hasI || c.hasJ || c.hasK {
		i, j, k := 0.0, 0.0, 0.0
		if c.hasI {
			i = c.i * scale
		}
		if c.hasJ {
			j = c.j * scale
		}
		if c.hasK {
			k = c.k * scale
		}
		center = geom.Vec3{X: start.X + i, Y: start.Y + j, Z: start.Z + k}
	} else if c.hasR {
		var err error
		center, err = CenterFromR(st.plane, start, end, c.r*scale, cw)
		if err != nil {
			return err
		}
	} else {
		return fmt.Errorf("arc at line %d needs IJK or R", line)
	}
	r0 := planarRadius(st.plane, center, start)
	r1 := planarRadius(st.plane, center, end)
	if r0 < 1e-9 {
		return fmt.Errorf("arc at line %d has zero radius", line)
	}
	if math.Abs(r0-r1) > math.Max(0.05, 0.002*r0) {
		return fmt.Errorf("arc at line %d does not close: start radius %.4f mm, end radius %.4f mm", line, r0, r1)
	}
	full := planarDist(st.plane, start, end) < 1e-3 && (c.hasI || c.hasJ || c.hasK)
	a0 := planeAngle(st.plane, center, start)
	a1 := planeAngle(st.plane, center, end)
	sweep := sweepAngle(a0, a1, cw, full)
	m := st.snapshot(line, "arc")
	m.From = st.pos
	m.To = target
	m.Feed = feed
	m.Plane = st.plane
	m.Center = geomToVec(center)
	m.Sweep = sweep
	st.pos = target
	*motions = append(*motions, m)
	return nil
}

func (st *state) emit(motions *[]Motion, line int, kind string, to pose, feed float64, cycle string) {
	if samePose(st.pos, to) && kind != "arc" {
		st.pos = to
		return
	}
	m := st.snapshot(line, kind)
	m.From = st.pos
	m.To = to
	m.Feed = feed
	m.Cycle = cycle
	st.pos = to
	*motions = append(*motions, m)
}

func (st *state) marker(motions *[]Motion, line int, kind string) {
	m := st.snapshot(line, kind)
	m.From, m.To = st.pos, st.pos
	*motions = append(*motions, m)
}

func (st *state) snapshot(line int, kind string) Motion {
	return Motion{
		Line:      line,
		Kind:      kind,
		RPM:       st.rpm,
		SpindleOn: st.spindleOn,
		SpindleCW: st.spindleCW,
		Tool:      st.tool,
		Plane:     st.plane,
	}
}

func (st *state) cuttingFeed(line int) float64 {
	if st.feed > 1e-6 {
		return st.feed
	}
	st.warn(line, "feed_missing", "cutting move has no feed rate; using 250 mm/min")
	st.feed = 250
	return st.feed
}

func (st *state) applyRotary(c collected) {
	if c.hasA {
		if st.abs {
			st.pos.A = c.a
		} else {
			st.pos.A += c.a
		}
	}
	if c.hasB {
		if st.abs {
			st.pos.B = c.b
		} else {
			st.pos.B += c.b
		}
	}
	if c.hasC {
		if st.abs {
			st.pos.C = c.c
		} else {
			st.pos.C += c.c
		}
	}
}

func (st *state) setWCS(code int) {
	if code == st.wcs {
		return
	}
	// The tool stays put; the displayed work coordinates change.
	st.wcs = code
	off := st.offset()
	st.prog = vec{X: st.pos.X - off.X, Y: st.pos.Y - off.Y, Z: st.pos.Z - off.Z}
}

func (st *state) offset() geom.Vec3 {
	if st.cfg.Offsets == nil {
		return geom.Vec3{}
	}
	return st.cfg.Offsets[st.wcs]
}

func (st *state) lookup(n int) model.Tool {
	if n == 0 {
		if t, ok := st.cfg.Tools[st.staged]; ok {
			n = st.staged
			t.Number = n
			return t.Normalize()
		}
	}
	if t, ok := st.cfg.Tools[n]; ok {
		t.Number = n
		return t.Normalize()
	}
	if n != 0 && !st.defaultToolNoted {
		st.defaultToolNoted = true
		st.warn(0, "default_tool", fmt.Sprintf("tool T%d is not in the library; using a 10 mm flat endmill", n))
	}
	t := model.Tool{Number: n, Kind: "flat", Diameter: 10, Flutes: 4, Grade: "carbide"}
	return t.Normalize()
}

func (st *state) warn(line int, kind, msg string) {
	st.diags = append(st.diags, model.Diagnostic{Line: line, Severity: "warning", Kind: kind, Message: msg})
}

func (st *state) note(line int, kind, msg string) {
	st.diags = append(st.diags, model.Diagnostic{Line: line, Severity: "info", Kind: kind, Message: msg})
}

func isG(g, want float64) bool { return math.Abs(g-want) < 1e-3 }

func hasG(gs []float64, want float64) bool {
	for _, g := range gs {
		if isG(g, want) {
			return true
		}
	}
	return false
}

func samePose(a, b pose) bool {
	const tol = 1e-9
	return math.Abs(a.X-b.X) < tol && math.Abs(a.Y-b.Y) < tol && math.Abs(a.Z-b.Z) < tol &&
		math.Abs(a.A-b.A) < tol && math.Abs(a.B-b.B) < tol && math.Abs(a.C-b.C) < tol
}
