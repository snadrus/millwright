// Package model is the shared description of a verification job and its report.
package model

import (
	"math"
	"strings"

	"cncsim/internal/geom"
)

// Tool is one cutter in the program tool table.
type Tool struct {
	Number         int     `json:"number"`
	Name           string  `json:"name,omitempty"`
	Kind           string  `json:"kind"` // flat, ball, bull, drill
	Diameter       float64 `json:"diameter"`
	Flutes         int     `json:"flutes"`
	StickOut       float64 `json:"stickOut"`
	FluteLength    float64 `json:"fluteLength"`
	ShankDiameter  float64 `json:"shankDiameter"`
	HolderDiameter float64 `json:"holderDiameter"`
	HolderLength   float64 `json:"holderLength"`
	CornerRadius   float64 `json:"cornerRadius"`
	PointAngle     float64 `json:"pointAngle"`
	Grade          string  `json:"grade"` // carbide or hss
}

func (t Tool) Radius() float64 { return t.Diameter / 2 }

// Normalize fills unspecified geometry with shop-floor defaults.
func (t Tool) Normalize() Tool {
	if t.Kind == "" {
		t.Kind = "flat"
	}
	switch strings.ToLower(t.Kind) {
	case "flat", "ball", "bull", "drill":
		t.Kind = strings.ToLower(t.Kind)
	default:
		t.Kind = "flat"
	}
	if t.Diameter <= 0 {
		t.Diameter = 10
	}
	if t.Flutes <= 0 {
		if t.Kind == "drill" {
			t.Flutes = 2
		} else {
			t.Flutes = 4
		}
	}
	if t.FluteLength <= 0 {
		t.FluteLength = t.Diameter * 2.2
	}
	if t.StickOut < t.FluteLength {
		if t.StickOut <= 0 {
			t.StickOut = t.FluteLength + t.Diameter
		} else {
			t.StickOut = t.FluteLength
		}
	}
	if t.ShankDiameter <= 0 {
		t.ShankDiameter = t.Diameter
	}
	if t.HolderDiameter <= 0 {
		t.HolderDiameter = math.Max(t.Diameter*3, 38)
	}
	if t.HolderLength <= 0 {
		t.HolderLength = 36
	}
	if t.Kind == "ball" {
		t.CornerRadius = t.Diameter / 2
	}
	if t.Kind == "bull" && t.CornerRadius <= 0 {
		t.CornerRadius = t.Diameter / 4
	}
	if t.Kind == "drill" && (t.PointAngle <= 1 || t.PointAngle >= 179) {
		t.PointAngle = 118
	}
	if t.CornerRadius < 0 {
		t.CornerRadius = 0
	}
	if t.CornerRadius > t.Radius() {
		t.CornerRadius = t.Radius()
	}
	if t.Grade == "" {
		t.Grade = "carbide"
	}
	t.Grade = strings.ToLower(t.Grade)
	return t
}

// YoungMPa is the tool bending modulus.
func (t Tool) YoungMPa() float64 {
	if strings.EqualFold(t.Grade, "hss") {
		return 210000
	}
	return 600000
}

// Box is an axis-aligned solid in the workpiece frame (mm).
type Box struct {
	Min geom.Vec3 `json:"min"`
	Max geom.Vec3 `json:"max"`
}

// Fixture is a vise jaw, clamp, or tombstone the tool must not touch.
type Fixture struct {
	Name string    `json:"name"`
	Min  geom.Vec3 `json:"min"`
	Max  geom.Vec3 `json:"max"`
}

// Offset is a work coordinate origin (G54 is code 54).
type Offset struct {
	Code   int       `json:"code"`
	Origin geom.Vec3 `json:"origin"`
}

// Limits are travel, spindle, and process thresholds.
// A zero min/max pair means "use the built-in default".
type Limits struct {
	X                [2]float64 `json:"x"`
	Y                [2]float64 `json:"y"`
	Z                [2]float64 `json:"z"`
	A                [2]float64 `json:"a"`
	B                [2]float64 `json:"b"`
	C                [2]float64 `json:"c"`
	WarnDeflectionUM float64    `json:"warnDeflectionUM"`
	MaxDeflectionUM  float64    `json:"maxDeflectionUM"`
	SpindleKW        float64    `json:"spindleKW"`
	AllowBendMPa     float64    `json:"allowBendMPa"`
	RapidFeed        float64    `json:"rapidFeed"`
	RotaryRapid      float64    `json:"rotaryRapid"`
}

// Request is one verification job.
type Request struct {
	GCode       string                `json:"gcode"`
	Material    string                `json:"material"`
	Stock       Box                   `json:"stock"`
	Fixtures    []Fixture             `json:"fixtures"`
	Tools       []Tool                `json:"tools"`
	WorkOffsets []Offset              `json:"workOffsets,omitempty"`
	Limits      Limits                `json:"limits"`
	Cell        float64               `json:"cell"`
	Frames      int                   `json:"frames"`
	Start       geom.Pose             `json:"start"`
	HasStart    bool                  `json:"hasStart"`
	Progress    func(done, total int) `json:"-"`
}

// Diagnostic is a parser or post-processor note.
type Diagnostic struct {
	Line     int    `json:"line"`
	Severity string `json:"severity"`
	Kind     string `json:"kind"`
	Message  string `json:"message"`
}

// Alert is a verification finding tied to a source line.
type Alert struct {
	Severity string  `json:"severity"`
	Kind     string  `json:"kind"`
	Line     int     `json:"line"`
	Block    int     `json:"block"`
	Time     float64 `json:"time"`
	Message  string  `json:"message"`
}

// BlockReport is the physics and motion record for one planned move.
type BlockReport struct {
	Index        int         `json:"index"`
	Line         int         `json:"line"`
	Kind         string      `json:"kind"`
	Path         []geom.Vec3 `json:"path"`
	A0           float64     `json:"a0"`
	B0           float64     `json:"b0"`
	C0           float64     `json:"c0"`
	A1           float64     `json:"a1"`
	B1           float64     `json:"b1"`
	C1           float64     `json:"c1"`
	Axis0        geom.Vec3   `json:"axis0"`
	Axis1        geom.Vec3   `json:"axis1"`
	Feed         float64     `json:"feed"`
	RPM          float64     `json:"rpm"`
	T0           float64     `json:"t0"`
	T1           float64     `json:"t1"`
	Ae           float64     `json:"ae"`
	Ap           float64     `json:"ap"`
	ChipLoad     float64     `json:"chipLoad"`
	MeanChip     float64     `json:"meanChip"`
	MRR          float64     `json:"mrr"`
	Force        float64     `json:"force"`
	AvgForce     float64     `json:"avgForce"`
	Ft           float64     `json:"ft"`
	Fr           float64     `json:"fr"`
	Fa           float64     `json:"fa"`
	PowerKW      float64     `json:"powerKW"`
	TorqueNm     float64     `json:"torqueNm"`
	DeflectionUM float64     `json:"deflectionUM"`
	Volume       float64     `json:"volume"`
	Flags        []string    `json:"flags,omitempty"`
	ToolNumber   int         `json:"toolNumber"`
	Tool         Tool        `json:"tool"`
	SpindleOn    bool        `json:"spindleOn"`
}

// Frame is one stock mesh snapshot, quantized as little-endian base64.
type Frame struct {
	Block     int       `json:"block"`
	Time      float64   `json:"time"`
	Min       geom.Vec3 `json:"min"`
	Max       geom.Vec3 `json:"max"`
	Positions string    `json:"positions"`
	Indices   string    `json:"indices"`
	Triangles int       `json:"triangles"`
}

// Report is the verification result an engineer or agent reads.
type Report struct {
	OK               bool          `json:"ok"`
	Engine           string        `json:"engine"` // "simcore" when the Rust core was live, else "go"
	Material         string        `json:"material"`
	MaterialName     string        `json:"materialName"`
	CycleTimeSec     float64       `json:"cycleTimeSec"`
	VolumeRemovedMM3 float64       `json:"volumeRemovedMM3"`
	StockVolumeMM3   float64       `json:"stockVolumeMM3"`
	MaxForceN        float64       `json:"maxForceN"`
	MaxAvgForceN     float64       `json:"maxAvgForceN"`
	MaxDeflectionUM  float64       `json:"maxDeflectionUM"`
	MaxPowerKW       float64       `json:"maxPowerKW"`
	MaxTorqueNm      float64       `json:"maxTorqueNm"`
	MaxMRRMm3s       float64       `json:"maxMRRMm3s"`
	MaxChipLoad      float64       `json:"maxChipLoad"`
	Alerts           []Alert       `json:"alerts"`
	Blocks           []BlockReport `json:"blocks"`
	Motions          int           `json:"motions"`
	GridCells        [2]int        `json:"gridCells"`
	Cell             [2]float64    `json:"cell"`
	Stock            Box           `json:"stock"`
	Fixtures         []Fixture     `json:"fixtures"`
	Notes            []string      `json:"notes"`
	Diagnostics      []Diagnostic  `json:"diagnostics,omitempty"`
}

// Result is a report plus optional animated stock meshes.
type Result struct {
	Report Report  `json:"report"`
	Frames []Frame `json:"frames,omitempty"`
}
