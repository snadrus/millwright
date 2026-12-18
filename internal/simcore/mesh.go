package simcore

import "math"

// BoxMesh builds a closed AABB as twelve triangles.
func BoxMesh(min, max [3]float64) Mesh {
	x0, y0, z0 := min[0], min[1], min[2]
	x1, y1, z1 := max[0], max[1], max[2]
	v := [][3]float64{
		{x0, y0, z0}, {x1, y0, z0}, {x1, y1, z0}, {x0, y1, z0},
		{x0, y0, z1}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z1},
	}
	t := [][3]uint32{
		{0, 1, 2}, {0, 2, 3},
		{4, 6, 5}, {4, 7, 6},
		{0, 4, 5}, {0, 5, 1},
		{1, 5, 6}, {1, 6, 2},
		{2, 6, 7}, {2, 7, 3},
		{3, 7, 4}, {3, 4, 0},
	}
	return Mesh{Vertices: v, Triangles: t}
}

// CapsuleMesh approximates a finite cylinder (tool flute / shank / holder)
// as a prism with `sides` faces. a and b are the axis endpoints in mm.
func CapsuleMesh(a, b [3]float64, radius float64, sides int) Mesh {
	if sides < 6 {
		sides = 6
	}
	if radius <= 0 {
		return Mesh{}
	}
	dx := b[0] - a[0]
	dy := b[1] - a[1]
	dz := b[2] - a[2]
	length := math.Hypot(dx, math.Hypot(dy, dz))
	if length < 1e-9 {
		b = [3]float64{a[0], a[1], a[2] + 1e-3}
		dx, dy, dz, length = 0, 0, 1e-3, 1e-3
	}
	ax, ay, az := dx/length, dy/length, dz/length
	// Build an orthonormal basis around the axis.
	var ux, uy, uz float64
	if math.Abs(ax) < 0.9 {
		ux, uy, uz = 0, -az, ay
	} else {
		ux, uy, uz = -az, 0, ax
	}
	ulen := math.Hypot(ux, math.Hypot(uy, uz))
	ux, uy, uz = ux/ulen, uy/ulen, uz/ulen
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	verts := make([][3]float64, 0, sides*2)
	for i := 0; i < sides; i++ {
		ang := 2 * math.Pi * float64(i) / float64(sides)
		c, s := math.Cos(ang), math.Sin(ang)
		ox := (ux*c + vx*s) * radius
		oy := (uy*c + vy*s) * radius
		oz := (uz*c + vz*s) * radius
		verts = append(verts, [3]float64{a[0] + ox, a[1] + oy, a[2] + oz})
	}
	for i := 0; i < sides; i++ {
		ang := 2 * math.Pi * float64(i) / float64(sides)
		c, s := math.Cos(ang), math.Sin(ang)
		ox := (ux*c + vx*s) * radius
		oy := (uy*c + vy*s) * radius
		oz := (uz*c + vz*s) * radius
		verts = append(verts, [3]float64{b[0] + ox, b[1] + oy, b[2] + oz})
	}
	tris := make([][3]uint32, 0, sides*2)
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		i0 := uint32(i)
		i1 := uint32(j)
		i2 := uint32(sides + i)
		i3 := uint32(sides + j)
		tris = append(tris, [3]uint32{i0, i1, i3}, [3]uint32{i0, i3, i2})
	}
	return Mesh{Vertices: verts, Triangles: tris}
}
