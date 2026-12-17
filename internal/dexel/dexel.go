// Package dexel removes tool swept volumes from a Z-dexel workpiece.
// Each XY column stores the solid Z intervals that remain. Vertical tools use
// an exact disk/capsule footprint; tilted tools stamp the convex cutter along
// the move. The representation is a clean-room height-segment model, not a
// port of any GPL material-removal kernel.
package dexel

import (
	"math"

	"cncsim/internal/geom"
	"cncsim/internal/model"
)

// Interval is a closed solid span along Z, in millimetres.
type Interval struct {
	Lo float64
	Hi float64
}

// Grid is one workpiece.
type Grid struct {
	MinX, MinY   float64
	CellX, CellY float64
	NX, NY       int
	ZMin, ZMax   float64
	cols         [][]Interval
}

// Mesh is a triangle soup of the remaining stock surface.
type Mesh struct {
	Min, Max  geom.Vec3
	Positions []float32
	Indices   []uint32
}

// NewBox builds a rectangular stock. cell is the requested XY spacing;
// the actual spacing divides the stock exactly.
func NewBox(min, max geom.Vec3, cell float64) *Grid {
	if cell <= 0 {
		cell = 1
	}
	sx := max.X - min.X
	sy := max.Y - min.Y
	nx := int(math.Round(sx / cell))
	ny := int(math.Round(sy / cell))
	if nx < 2 {
		nx = 2
	}
	if ny < 2 {
		ny = 2
	}
	g := &Grid{
		MinX:  min.X,
		MinY:  min.Y,
		CellX: sx / float64(nx),
		CellY: sy / float64(ny),
		NX:    nx,
		NY:    ny,
		ZMin:  min.Z,
		ZMax:  max.Z,
		cols:  make([][]Interval, nx*ny),
	}
	for i := range g.cols {
		g.cols[i] = []Interval{{Lo: min.Z, Hi: max.Z}}
	}
	return g
}

// Volume is the remaining solid volume in mm³.
func (g *Grid) Volume() float64 {
	area := g.CellX * g.CellY
	var v float64
	for _, col := range g.cols {
		for _, s := range col {
			v += (s.Hi - s.Lo) * area
		}
	}
	return v
}

// SolidAt reports whether a workpiece-frame point is still material.
func (g *Grid) SolidAt(p geom.Vec3) bool {
	i, j, ok := g.index(p.X, p.Y)
	if !ok {
		return false
	}
	for _, s := range g.cols[g.at(i, j)] {
		if p.Z >= s.Lo && p.Z <= s.Hi {
			return true
		}
	}
	return false
}

// Overlap is how much of [lo, hi] is still solid in a column.
func (g *Grid) Overlap(i, j int, lo, hi float64) float64 {
	if hi <= lo || i < 0 || j < 0 || i >= g.NX || j >= g.NY {
		return 0
	}
	var o float64
	for _, s := range g.cols[g.at(i, j)] {
		a := math.Max(s.Lo, lo)
		b := math.Min(s.Hi, hi)
		if b > a {
			o += b - a
		}
	}
	return o
}

// VisitRadius calls fn for every column whose center lies inside the circle.
func (g *Grid) VisitRadius(cx, cy, r float64, fn func(i, j int, px, py, d float64)) {
	g.visit(cx, cy, r, fn)
}

// CarveSegment removes the swept cutting portion of the tool.
// Axes point from the tip toward the holder. Vertical moves are exact
// footprints; tilted moves are stamped at sub-cell spacing.
func (g *Grid) CarveSegment(p0, p1, axis0, axis1 geom.Vec3, tool model.Tool) float64 {
	tool = tool.Normalize()
	axis0 = axis0.Norm()
	axis1 = axis1.Norm()
	if axis0.Z > 0.999 && axis1.Z > 0.999 {
		return g.carveVertical(p0, p1, tool)
	}
	return g.carveGeneral(p0, p1, axis0, axis1, tool)
}

// HitsBody reports whether a cylindrical sleeve on the tool axis intersects
// remaining stock. h0 and h1 are distances from the tip along the axis.
func (g *Grid) HitsBody(tip, axis geom.Vec3, h0, h1, radius float64) bool {
	if radius <= 0 || h1 <= h0+1e-6 {
		return false
	}
	axis = axis.Norm()
	if axis.Z > 0.998 {
		return g.hitsVertical(tip.X, tip.Y, radius, tip.Z+h0, tip.Z+h1)
	}
	return g.bodyOverlaps(tip, axis, h0, h1, radius)
}

func (g *Grid) carveVertical(p0, p1 geom.Vec3, tool model.Tool) float64 {
	horiz := math.Hypot(p1.X-p0.X, p1.Y-p0.Y)
	dz := math.Abs(p1.Z - p0.Z)
	if horiz < 1e-6 {
		return g.carveDisk(p0.X, p0.Y, math.Min(p0.Z, p1.Z), math.Max(p0.Z, p1.Z), tool)
	}
	if dz < 1e-4 {
		return g.carveCapsule(p0.X, p0.Y, p1.X, p1.Y, p0.Z, p1.Z, tool)
	}
	length := math.Hypot(horiz, dz)
	step := math.Min(g.CellX, g.CellY) * 0.5
	if step < 0.15 {
		step = 0.15
	}
	n := int(math.Ceil(length / step))
	if n < 1 {
		n = 1
	}
	if n > 4000 {
		n = 4000
	}
	var vol float64
	for i := 0; i < n; i++ {
		t0 := float64(i) / float64(n)
		t1 := float64(i+1) / float64(n)
		a := geom.Lerp(p0, p1, t0)
		b := geom.Lerp(p0, p1, t1)
		vol += g.carveCapsule(a.X, a.Y, b.X, b.Y, a.Z, b.Z, tool)
	}
	return vol
}

func (g *Grid) carveGeneral(p0, p1, a0, a1 geom.Vec3, tool model.Tool) float64 {
	length := p0.Sub(p1).Len()
	ang := math.Acos(clamp(a0.Dot(a1), -1, 1))
	step := math.Min(g.CellX, g.CellY) * 0.55
	if step < 0.2 {
		step = 0.2
	}
	n := int(math.Ceil(length / step))
	nAng := int(math.Ceil(ang / (4 * math.Pi / 180)))
	if nAng > n {
		n = nAng
	}
	if n < 1 {
		n = 1
	}
	if n > 500 {
		n = 500
	}
	var vol float64
	for i := 0; i <= n; i++ {
		t := 0.0
		if n > 0 {
			t = float64(i) / float64(n)
		}
		tip := geom.Lerp(p0, p1, t)
		axis := geom.Lerp(a0, a1, t).Norm()
		vol += g.stamp(tip, axis, tool)
	}
	return vol
}

func (g *Grid) carveDisk(cx, cy, zMin, zMax float64, tool model.Tool) float64 {
	var vol float64
	g.visit(cx, cy, tool.Radius(), func(i, j int, px, py, d float64) {
		zb := bottomZ(d, zMin, tool)
		zt := zMax + tool.FluteLength
		vol += g.carve(i, j, zb, zt)
	})
	return vol
}

func (g *Grid) carveCapsule(ax, ay, bx, by, z0, z1 float64, tool model.Tool) float64 {
	r := tool.Radius()
	minX := math.Min(ax, bx) - r
	maxX := math.Max(ax, bx) + r
	minY := math.Min(ay, by) - r
	maxY := math.Max(ay, by) + r
	i0, i1 := g.clampI(minX, maxX)
	j0, j1 := g.clampJ(minY, maxY)
	var vol float64
	for i := i0; i <= i1; i++ {
		px := g.MinX + (float64(i)+0.5)*g.CellX
		for j := j0; j <= j1; j++ {
			py := g.MinY + (float64(j)+0.5)*g.CellY
			d := distPointSeg2D(px, py, ax, ay, bx, by)
			if d > r {
				continue
			}
			// On a short ramp the lower tip is the conservative profile.
			zTip := math.Min(z0, z1)
			zb := bottomZ(d, zTip, tool)
			zt := math.Max(z0, z1) + tool.FluteLength
			vol += g.carve(i, j, zb, zt)
		}
	}
	return vol
}

func (g *Grid) stamp(tip, axis geom.Vec3, tool model.Tool) float64 {
	r := tool.Radius()
	reach := tool.FluteLength
	far := tip.Add(axis.Mul(reach))
	minX := math.Min(tip.X, far.X) - r
	maxX := math.Max(tip.X, far.X) + r
	minY := math.Min(tip.Y, far.Y) - r
	maxY := math.Max(tip.Y, far.Y) + r
	z0 := math.Min(tip.Z, far.Z) - r - 0.2
	z1 := math.Max(tip.Z, far.Z) + r + 0.2
	i0, i1 := g.clampI(minX, maxX)
	j0, j1 := g.clampJ(minY, maxY)
	step := math.Min(g.CellX, g.CellY) * 0.5
	if r > 0 && step > r/2 {
		step = r / 2
	}
	var vol float64
	for i := i0; i <= i1; i++ {
		px := g.MinX + (float64(i)+0.5)*g.CellX
		for j := j0; j <= j1; j++ {
			py := g.MinY + (float64(j)+0.5)*g.CellY
			lo, hi, ok := zSpan(z0, z1, step, func(z float64) bool {
				return insideCutting(geom.Vec3{X: px, Y: py, Z: z}, tip, axis, tool)
			})
			if ok {
				vol += g.carve(i, j, lo, hi)
			}
		}
	}
	return vol
}

func (g *Grid) bodyOverlaps(tip, axis geom.Vec3, h0, h1, radius float64) bool {
	a := tip.Add(axis.Mul(h0))
	b := tip.Add(axis.Mul(h1))
	minX := math.Min(a.X, b.X) - radius
	maxX := math.Max(a.X, b.X) + radius
	minY := math.Min(a.Y, b.Y) - radius
	maxY := math.Max(a.Y, b.Y) + radius
	z0 := math.Min(a.Z, b.Z) - radius
	z1 := math.Max(a.Z, b.Z) + radius
	i0, i1 := g.clampI(minX, maxX)
	j0, j1 := g.clampJ(minY, maxY)
	step := math.Min(g.CellX, g.CellY) * 0.5
	if step > radius/2 && radius > 0 {
		step = radius / 2
	}
	for i := i0; i <= i1; i++ {
		px := g.MinX + (float64(i)+0.5)*g.CellX
		for j := j0; j <= j1; j++ {
			py := g.MinY + (float64(j)+0.5)*g.CellY
			lo, hi, ok := zSpan(z0, z1, step, func(z float64) bool {
				return insideCylinder(geom.Vec3{X: px, Y: py, Z: z}, tip, axis, h0, h1, radius)
			})
			if ok && g.Overlap(i, j, lo, hi) > 0.02 {
				return true
			}
		}
	}
	return false
}

func (g *Grid) hitsVertical(cx, cy, radius, z0, z1 float64) bool {
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if z0 >= g.ZMax-1e-3 || radius <= 0 {
		return false
	}
	hit := false
	g.visit(cx, cy, radius, func(i, j int, px, py, d float64) {
		if hit {
			return
		}
		if g.Overlap(i, j, z0, z1) > 0.02 {
			hit = true
		}
	})
	return hit
}

func (g *Grid) carve(i, j int, lo, hi float64) float64 {
	if hi <= lo || i < 0 || j < 0 || i >= g.NX || j >= g.NY {
		return 0
	}
	id := g.at(i, j)
	next, thick := subtract(g.cols[id], lo, hi)
	g.cols[id] = next
	return thick * g.CellX * g.CellY
}

func (g *Grid) at(i, j int) int { return i*g.NY + j }

func (g *Grid) index(x, y float64) (int, int, bool) {
	i := int(math.Floor((x - g.MinX) / g.CellX))
	j := int(math.Floor((y - g.MinY) / g.CellY))
	if i < 0 || j < 0 || i >= g.NX || j >= g.NY {
		return 0, 0, false
	}
	return i, j, true
}

func (g *Grid) clampI(minX, maxX float64) (int, int) {
	i0 := int(math.Floor((minX - g.MinX) / g.CellX))
	i1 := int(math.Floor((maxX - g.MinX) / g.CellX))
	if i0 < 0 {
		i0 = 0
	}
	if i1 >= g.NX {
		i1 = g.NX - 1
	}
	return i0, i1
}

func (g *Grid) clampJ(minY, maxY float64) (int, int) {
	j0 := int(math.Floor((minY - g.MinY) / g.CellY))
	j1 := int(math.Floor((maxY - g.MinY) / g.CellY))
	if j0 < 0 {
		j0 = 0
	}
	if j1 >= g.NY {
		j1 = g.NY - 1
	}
	return j0, j1
}

func (g *Grid) visit(cx, cy, r float64, fn func(i, j int, px, py, d float64)) {
	if r <= 0 {
		return
	}
	i0, i1 := g.clampI(cx-r, cx+r)
	j0, j1 := g.clampJ(cy-r, cy+r)
	r2 := r * r
	for i := i0; i <= i1; i++ {
		px := g.MinX + (float64(i)+0.5)*g.CellX
		for j := j0; j <= j1; j++ {
			py := g.MinY + (float64(j)+0.5)*g.CellY
			dx, dy := px-cx, py-cy
			if dx*dx+dy*dy <= r2 {
				fn(i, j, px, py, math.Sqrt(dx*dx+dy*dy))
			}
		}
	}
}

func subtract(src []Interval, lo, hi float64) ([]Interval, float64) {
	if hi <= lo+1e-12 {
		return src, 0
	}
	out := make([]Interval, 0, len(src)+1)
	var removed float64
	for _, s := range src {
		if s.Hi <= lo || s.Lo >= hi {
			if s.Hi-s.Lo > 1e-6 {
				out = append(out, s)
			}
			continue
		}
		oLo := math.Max(s.Lo, lo)
		oHi := math.Min(s.Hi, hi)
		if oHi > oLo {
			removed += oHi - oLo
		}
		if s.Lo < lo-1e-9 {
			out = append(out, Interval{Lo: s.Lo, Hi: lo})
		}
		if s.Hi > hi+1e-9 {
			out = append(out, Interval{Lo: hi, Hi: s.Hi})
		}
	}
	return out, removed
}

func bottomZ(d, zTip float64, tool model.Tool) float64 {
	r := tool.Radius()
	switch tool.Kind {
	case "ball":
		if d >= r {
			return zTip + r
		}
		return zTip + r - math.Sqrt(r*r-d*d)
	case "bull":
		cr := tool.CornerRadius
		if cr <= 1e-9 {
			return zTip
		}
		flat := r - cr
		if d <= flat {
			return zTip
		}
		dd := d - flat
		if dd >= cr {
			return zTip + cr
		}
		return zTip + cr - math.Sqrt(cr*cr-dd*dd)
	case "drill":
		ang := tool.PointAngle
		if ang <= 1 || ang >= 179 {
			return zTip
		}
		tn := math.Tan(ang * math.Pi / 360)
		if tn < 1e-8 {
			return zTip
		}
		return zTip + d/tn
	default:
		return zTip
	}
}

func insideCutting(p, tip, axis geom.Vec3, tool model.Tool) bool {
	d := p.Sub(tip)
	h := d.Dot(axis)
	radial := d.Sub(axis.Mul(h)).Len()
	r := tool.Radius()
	if h < -1e-3 || h > tool.FluteLength+1e-3 || radial > r+1e-3 {
		return false
	}
	if tool.Kind == "drill" && tool.PointAngle > 1 && tool.PointAngle < 179 {
		tn := math.Tan(tool.PointAngle * math.Pi / 360)
		if tn < 1e-8 {
			return radial <= r+1e-3
		}
		hCone := r / tn
		if h < hCone {
			return radial <= h*tn+1e-3
		}
		return true
	}
	cr := tool.CornerRadius
	if tool.Kind == "flat" {
		cr = 0
	}
	if h+1e-3 >= cr {
		return true
	}
	rise := cr - h
	lim := (r - cr) + math.Sqrt(math.Max(0, cr*cr-rise*rise))
	return radial <= lim+1e-3
}

func insideCylinder(p, tip, axis geom.Vec3, h0, h1, radius float64) bool {
	d := p.Sub(tip)
	h := d.Dot(axis)
	if h < h0-1e-3 || h > h1+1e-3 {
		return false
	}
	return d.Sub(axis.Mul(h)).Len() <= radius+1e-3
}

func zSpan(z0, z1, step float64, inside func(float64) bool) (float64, float64, bool) {
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if step < 0.05 {
		step = 0.05
	}
	found := false
	seed := z0
	for z := z0; z <= z1+step*0.1; z += step {
		if inside(z) {
			seed = z
			found = true
			break
		}
	}
	if !found {
		return 0, 0, false
	}
	lo := z0
	if inside(z0) {
		lo = z0
	} else {
		outZ := z0
		for z := seed; z >= z0; z -= step {
			if !inside(z) {
				outZ = z
				break
			}
		}
		lo = bisect(outZ, seed, inside)
	}
	hi := z1
	if inside(z1) {
		hi = z1
	} else {
		outZ := z1
		for z := seed; z <= z1; z += step {
			if !inside(z) {
				outZ = z
				break
			}
		}
		hi = bisect(outZ, seed, inside)
	}
	if hi < lo {
		lo, hi = hi, lo
	}
	return lo, hi, hi-lo > 1e-4
}

func bisect(outZ, inZ float64, inside func(float64) bool) float64 {
	for i := 0; i < 22; i++ {
		mid := 0.5 * (outZ + inZ)
		if inside(mid) {
			inZ = mid
		} else {
			outZ = mid
		}
	}
	return inZ
}

func distPointSeg2D(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	l2 := dx*dx + dy*dy
	if l2 < 1e-18 {
		return math.Hypot(px-ax, py-ay)
	}
	t := ((px-ax)*dx + (py-ay)*dy) / l2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
