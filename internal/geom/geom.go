// Package geom holds the small vector helpers the simulator needs.
package geom

import "math"

// Vec3 is a Cartesian vector in millimetres (or a unit direction).
type Vec3 struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

// Pose is a tool-center point plus rotary axis angles in degrees.
type Pose struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
	A float64 `json:"a"`
	B float64 `json:"b"`
	C float64 `json:"c"`
}

func (p Pose) XYZ() Vec3 { return Vec3{p.X, p.Y, p.Z} }

func (v Vec3) Add(o Vec3) Vec3 { return Vec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z} }
func (v Vec3) Sub(o Vec3) Vec3 { return Vec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z} }
func (v Vec3) Mul(s float64) Vec3 {
	return Vec3{v.X * s, v.Y * s, v.Z * s}
}
func (v Vec3) Dot(o Vec3) float64 { return v.X*o.X + v.Y*o.Y + v.Z*o.Z }
func (v Vec3) Cross(o Vec3) Vec3 {
	return Vec3{
		v.Y*o.Z - v.Z*o.Y,
		v.Z*o.X - v.X*o.Z,
		v.X*o.Y - v.Y*o.X,
	}
}
func (v Vec3) Len() float64 { return math.Sqrt(v.Dot(v)) }

func (v Vec3) Norm() Vec3 {
	l := v.Len()
	if l < 1e-15 {
		return Vec3{Z: 1}
	}
	return v.Mul(1 / l)
}

func Lerp(a, b Vec3, t float64) Vec3 {
	return Vec3{
		a.X + (b.X-a.X)*t,
		a.Y + (b.Y-a.Y)*t,
		a.Z + (b.Z-a.Z)*t,
	}
}

func LerpPose(a, b Pose, t float64) Pose {
	return Pose{
		X: a.X + (b.X-a.X)*t,
		Y: a.Y + (b.Y-a.Y)*t,
		Z: a.Z + (b.Z-a.Z)*t,
		A: a.A + (b.A-a.A)*t,
		B: a.B + (b.B-a.B)*t,
		C: a.C + (b.C-a.C)*t,
	}
}

// DistPointAABB is the Euclidean distance from p to an axis-aligned box.
func DistPointAABB(p, bmin, bmax Vec3) float64 {
	dx, dy, dz := 0.0, 0.0, 0.0
	if p.X < bmin.X {
		dx = bmin.X - p.X
	} else if p.X > bmax.X {
		dx = p.X - bmax.X
	}
	if p.Y < bmin.Y {
		dy = bmin.Y - p.Y
	} else if p.Y > bmax.Y {
		dy = p.Y - bmax.Y
	}
	if p.Z < bmin.Z {
		dz = bmin.Z - p.Z
	} else if p.Z > bmax.Z {
		dz = p.Z - bmax.Z
	}
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// DistSegAABB is the distance from segment ab to an axis-aligned box.
// Distance along a segment to a convex set is convex, so a golden-section
// search on the segment parameter is exact for practical tolerances.
func DistSegAABB(a, b, bmin, bmax Vec3) float64 {
	da := DistPointAABB(a, bmin, bmax)
	db := DistPointAABB(b, bmin, bmax)
	best := da
	if db < best {
		best = db
	}
	if best == 0 {
		return 0
	}
	lo, hi := 0.0, 1.0
	const invPhi = 0.618033988749895
	t1 := hi - (hi-lo)*invPhi
	t2 := lo + (hi-lo)*invPhi
	d1 := DistPointAABB(Lerp(a, b, t1), bmin, bmax)
	d2 := DistPointAABB(Lerp(a, b, t2), bmin, bmax)
	for i := 0; i < 40; i++ {
		if d1 < d2 {
			hi = t2
			t2, d2 = t1, d1
			t1 = hi - (hi-lo)*invPhi
			d1 = DistPointAABB(Lerp(a, b, t1), bmin, bmax)
		} else {
			lo = t1
			t1, d1 = t2, d2
			t2 = lo + (hi-lo)*invPhi
			d2 = DistPointAABB(Lerp(a, b, t2), bmin, bmax)
		}
		if d1 == 0 || d2 == 0 {
			return 0
		}
	}
	if d1 < best {
		best = d1
	}
	if d2 < best {
		best = d2
	}
	return best
}

// Nearly reports whether two scalars match within an absolute tolerance.
func Nearly(a, b, tol float64) bool { return math.Abs(a-b) <= tol }
