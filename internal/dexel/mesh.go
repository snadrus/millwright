package dexel

import "cncsim/internal/geom"

// Mesh builds the exposed surface: the top of every solid span, undersides
// that are not the original stock bottom, and vertical walls where a column's
// solid differs from its neighbor.
func (g *Grid) Mesh() Mesh {
	b := &meshB{}
	empty := []Interval(nil)
	for i := 0; i < g.NX; i++ {
		x0 := g.MinX + float64(i)*g.CellX
		x1 := x0 + g.CellX
		for j := 0; j < g.NY; j++ {
			y0 := g.MinY + float64(j)*g.CellY
			y1 := y0 + g.CellY
			col := g.cols[g.at(i, j)]
			for _, iv := range col {
				if iv.Hi-iv.Lo < 1e-4 {
					continue
				}
				b.quad(
					geom.Vec3{x0, y0, iv.Hi}, geom.Vec3{x1, y0, iv.Hi},
					geom.Vec3{x1, y1, iv.Hi}, geom.Vec3{x0, y1, iv.Hi},
					geom.Vec3{Z: 1},
				)
				if iv.Lo > g.ZMin+1e-3 {
					b.quad(
						geom.Vec3{x0, y0, iv.Lo}, geom.Vec3{x0, y1, iv.Lo},
						geom.Vec3{x1, y1, iv.Lo}, geom.Vec3{x1, y0, iv.Lo},
						geom.Vec3{Z: -1},
					)
				}
			}
			var right, up []Interval
			if i+1 < g.NX {
				right = g.cols[g.at(i+1, j)]
			}
			if j+1 < g.NY {
				up = g.cols[g.at(i, j+1)]
			}
			g.emitX(b, col, right, x1, y0, y1, 1)
			g.emitX(b, right, col, x1, y0, y1, -1)
			g.emitY(b, col, up, y1, x0, x1, 1)
			g.emitY(b, up, col, y1, x0, x1, -1)
			if i == 0 {
				g.emitX(b, col, empty, x0, y0, y1, -1)
			}
			if j == 0 {
				g.emitY(b, col, empty, y0, x0, x1, -1)
			}
		}
	}
	if len(b.pos) == 0 {
		return Mesh{Min: geom.Vec3{g.MinX, g.MinY, g.ZMin}, Max: geom.Vec3{g.MinX + float64(g.NX)*g.CellX, g.MinY + float64(g.NY)*g.CellY, g.ZMax}}
	}
	return Mesh{Min: b.min, Max: b.max, Positions: b.pos, Indices: b.idx}
}

type meshB struct {
	pos      []float32
	idx      []uint32
	min, max geom.Vec3
	init     bool
}

func (g *Grid) emitX(b *meshB, src, other []Interval, x, y0, y1 float64, outward float64) {
	n := geom.Vec3{X: outward}
	for _, iv := range difference(src, other) {
		if iv.Hi-iv.Lo < 1e-4 {
			continue
		}
		b.quad(
			geom.Vec3{x, y0, iv.Lo}, geom.Vec3{x, y1, iv.Lo},
			geom.Vec3{x, y1, iv.Hi}, geom.Vec3{x, y0, iv.Hi},
			n,
		)
	}
}

func (g *Grid) emitY(b *meshB, src, other []Interval, y, x0, x1 float64, outward float64) {
	n := geom.Vec3{Y: outward}
	for _, iv := range difference(src, other) {
		if iv.Hi-iv.Lo < 1e-4 {
			continue
		}
		b.quad(
			geom.Vec3{x0, y, iv.Lo}, geom.Vec3{x1, y, iv.Lo},
			geom.Vec3{x1, y, iv.Hi}, geom.Vec3{x0, y, iv.Hi},
			n,
		)
	}
}

func difference(a, b []Interval) []Interval {
	parts := append([]Interval(nil), a...)
	for _, cut := range b {
		next := make([]Interval, 0, len(parts)+1)
		for _, p := range parts {
			if p.Hi <= cut.Lo || p.Lo >= cut.Hi {
				next = append(next, p)
				continue
			}
			if p.Lo < cut.Lo {
				next = append(next, Interval{Lo: p.Lo, Hi: cut.Lo})
			}
			if p.Hi > cut.Hi {
				next = append(next, Interval{Lo: cut.Hi, Hi: p.Hi})
			}
		}
		parts = next
	}
	return parts
}

func (b *meshB) quad(a, c, d, e, outward geom.Vec3) {
	// Split a-c-d and a-d-e. Each triangle is flipped so its normal
	// agrees with the outward direction.
	b.tri(a, c, d, outward)
	b.tri(a, d, e, outward)
}

func (b *meshB) tri(a, c, d, outward geom.Vec3) {
	n := c.Sub(a).Cross(d.Sub(a))
	if n.Dot(outward) < 0 {
		c, d = d, c
	}
	ia := b.vert(a)
	ib := b.vert(c)
	ic := b.vert(d)
	b.idx = append(b.idx, ia, ib, ic)
}

func (b *meshB) vert(p geom.Vec3) uint32 {
	if !b.init {
		b.min, b.max = p, p
		b.init = true
	} else {
		if p.X < b.min.X {
			b.min.X = p.X
		}
		if p.Y < b.min.Y {
			b.min.Y = p.Y
		}
		if p.Z < b.min.Z {
			b.min.Z = p.Z
		}
		if p.X > b.max.X {
			b.max.X = p.X
		}
		if p.Y > b.max.Y {
			b.max.Y = p.Y
		}
		if p.Z > b.max.Z {
			b.max.Z = p.Z
		}
	}
	b.pos = append(b.pos, float32(p.X), float32(p.Y), float32(p.Z))
	return uint32(len(b.pos)/3 - 1)
}
