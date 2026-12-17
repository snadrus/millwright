package gcode

import "cncsim/internal/geom"

func vecToGeom(v vec) geom.Vec3 { return geom.Vec3{X: v.X, Y: v.Y, Z: v.Z} }

func geomToVec(v geom.Vec3) vec { return vec{v.X, v.Y, v.Z} }

func xyz(p pose) vec { return vec{p.X, p.Y, p.Z} }

func poseFromGeom(p geom.Pose) pose {
	return pose{X: p.X, Y: p.Y, Z: p.Z, A: p.A, B: p.B, C: p.C}
}

func poseToGeom(p pose) geom.Pose {
	return geom.Pose{X: p.X, Y: p.Y, Z: p.Z, A: p.A, B: p.B, C: p.C}
}

// Start is the move's initial tool-tip pose.
func (m Motion) Start() geom.Pose { return poseToGeom(m.From) }

// End is the move's final tool-tip pose.
func (m Motion) End() geom.Pose { return poseToGeom(m.To) }

// ArcCenter is the arc center in the workpiece frame.
func (m Motion) ArcCenter() geom.Vec3 { return vecToGeom(m.Center) }

// AxisAt returns the tip-to-holder direction at fraction t along the move.
func (m Motion) AxisAt(t float64) geom.Vec3 {
	return ToolAxis(
		m.From.A+(m.To.A-m.From.A)*t,
		m.From.B+(m.To.B-m.From.B)*t,
		m.From.C+(m.To.C-m.From.C)*t,
	)
}
