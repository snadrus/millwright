package gcode

import (
	"math"

	"cncsim/internal/geom"
)

// ToolAxis is the direction from the tool tip toward the holder.
//
// A, B, and C are degrees of TCP orientation:
//   - A+ pitches the holder from +Z toward +Y
//   - B+ pitches the holder from +Z toward +X
//   - C+ yaws the holder about Z, right-handed
//
// At A=B=C=0 the spindle is vertical and the holder is above the tip.
func ToolAxis(a, b, c float64) geom.Vec3 {
	ar := a * math.Pi / 180
	br := b * math.Pi / 180
	cr := c * math.Pi / 180
	// Rx with the sign chosen so A+ moves +Z toward +Y: (0, sin A, cos A).
	y := math.Sin(ar)
	z := math.Cos(ar)
	// Ry(B): (sin B * z, y, cos B * z) sends B+ toward +X.
	x2 := math.Sin(br) * z
	y2 := y
	z2 := math.Cos(br) * z
	return geom.Vec3{
		X: math.Cos(cr)*x2 - math.Sin(cr)*y2,
		Y: math.Sin(cr)*x2 + math.Cos(cr)*y2,
		Z: z2,
	}.Norm()
}
