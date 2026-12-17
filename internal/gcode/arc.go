package gcode

import (
	"fmt"
	"math"

	"cncsim/internal/geom"
)

func planeComponents(plane int, p geom.Vec3) (u, v, w float64) {
	switch plane {
	case 18:
		return p.X, p.Z, p.Y
	case 19:
		return p.Y, p.Z, p.X
	default:
		return p.X, p.Y, p.Z
	}
}

func fromPlane(plane int, u, v, w float64) geom.Vec3 {
	switch plane {
	case 18:
		return geom.Vec3{X: u, Y: w, Z: v}
	case 19:
		return geom.Vec3{X: w, Y: u, Z: v}
	default:
		return geom.Vec3{X: u, Y: v, Z: w}
	}
}

func planeAngle(plane int, center, p geom.Vec3) float64 {
	u, v, _ := planeComponents(plane, p)
	cu, cv, _ := planeComponents(plane, center)
	return math.Atan2(v-cv, u-cu)
}

func planarRadius(plane int, center, p geom.Vec3) float64 {
	u, v, _ := planeComponents(plane, p)
	cu, cv, _ := planeComponents(plane, center)
	return math.Hypot(u-cu, v-cv)
}

func planarDist(plane int, a, b geom.Vec3) float64 {
	au, av, _ := planeComponents(plane, a)
	bu, bv, _ := planeComponents(plane, b)
	return math.Hypot(au-bu, av-bv)
}

// sweepAngle returns the signed sweep from a0 to a1. Clockwise is negative.
// A full turn is requested explicitly because a zero chord is ambiguous.
func sweepAngle(a0, a1 float64, cw, full bool) float64 {
	if full {
		if cw {
			return -2 * math.Pi
		}
		return 2 * math.Pi
	}
	d := a1 - a0
	if cw {
		for d > 0 {
			d -= 2 * math.Pi
		}
		for d <= -2*math.Pi {
			d += 2 * math.Pi
		}
		if d == 0 {
			d = -2 * math.Pi
		}
		return d
	}
	for d < 0 {
		d += 2 * math.Pi
	}
	for d >= 2*math.Pi {
		d -= 2 * math.Pi
	}
	if d == 0 {
		return 2 * math.Pi
	}
	return d
}

// CenterFromR solves an R-word arc. Negative r selects the major arc,
// matching Fanuc / RS-274 practice. cw selects G02.
func CenterFromR(plane int, start, end geom.Vec3, r float64, cw bool) (geom.Vec3, error) {
	major := r < 0
	r = math.Abs(r)
	su, sv, sw := planeComponents(plane, start)
	eu, ev, _ := planeComponents(plane, end)
	dx, dy := eu-su, ev-sv
	d := math.Hypot(dx, dy)
	if d < 1e-9 {
		return geom.Vec3{}, fmt.Errorf("R-word arc needs distinct end point")
	}
	if r < d/2-1e-4 {
		return geom.Vec3{}, fmt.Errorf("radius %.4f is shorter than half the chord %.4f", r, d/2)
	}
	h := math.Sqrt(math.Max(0, r*r-(d/2)*(d/2)))
	// Left normal of the chord. CCW minor arcs sit on that side.
	nx, ny := -dy/d, dx/d
	sign := 1.0
	if cw {
		sign = -1
	}
	if major {
		sign = -sign
	}
	cu := (su+eu)/2 + sign*h*nx
	cv := (sv+ev)/2 + sign*h*ny
	return fromPlane(plane, cu, cv, sw), nil
}

func pointOnArc(plane int, center geom.Vec3, radius, angle, linear float64) geom.Vec3 {
	u := planeComponentsU(center, plane) + radius*math.Cos(angle)
	v := planeComponentsV(center, plane) + radius*math.Sin(angle)
	return fromPlane(plane, u, v, linear)
}

func planeComponentsU(center geom.Vec3, plane int) float64 {
	u, _, _ := planeComponents(plane, center)
	return u
}

func planeComponentsV(center geom.Vec3, plane int) float64 {
	_, v, _ := planeComponents(plane, center)
	return v
}
