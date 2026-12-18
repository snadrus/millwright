// Package physics evaluates mechanistic milling forces, spindle power,
// and cantilever tool deflection.
//
// The force model is the Altintas linear-edge law, which is the operational
// form of the Kienzle specific-pressure equation kc = kc1.1 * h^(-mc):
//
//	dF = kc1.1 * h^(1-mc) * dz + Ke * dz
//
// Coefficients are nominal carbide-tool values for verification, not a
// certified material card. When snadrus/simcore is available the registry
// cards replace elastic modulus, yield, density, and cutting coefficients.
package physics

import (
	"math"
	"strings"

	"cncsim/internal/simcore"
)

// Material is one stock alloy.
type Material struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Ktc           float64 `json:"ktc"` // N/mm^2, tangential specific force at h = 1 mm
	Krc           float64 `json:"krc"`
	Kac           float64 `json:"kac"`
	Kte           float64 `json:"kte"` // N/mm edge force
	Kre           float64 `json:"kre"`
	Kae           float64 `json:"kae"`
	Mc            float64 `json:"mc"` // Kienzle exponent; 0 reduces to a linear chip load
	YoungsMPa     float64 `json:"youngsMPa,omitempty"`
	YieldMPa      float64 `json:"yieldMPa,omitempty"`
	DensityGCm3   float64 `json:"densityGCm3,omitempty"`
	PoissonsRatio float64 `json:"poissonsRatio,omitempty"`
	SimcoreID     string  `json:"simcoreId,omitempty"`
	Source        string  `json:"source,omitempty"`
}

// Library is the built-in stock list (Go fallback; used by WASM and when
// simcore is not installed). Values match the pre-simcore Millwright cards
// plus 7075-T6 / 4140 so the public alloy list stays complete offline.
func Library() []Material {
	return []Material{
		{ID: "6061-T6", Name: "6061-T6 Aluminum", Ktc: 796, Krc: 168, Kac: 222, Kte: 27.7, Kre: 30.8, Kae: 1.4, Mc: 0.22, YoungsMPa: 68900, YieldMPa: 276, DensityGCm3: 2.7, PoissonsRatio: 0.33, SimcoreID: "al_6061_t6"},
		{ID: "7075-T6", Name: "7075-T6 Aluminum", Ktc: 820, Krc: 220, Kac: 180, Kte: 30, Kre: 34, Kae: 2, Mc: 0.22, YoungsMPa: 71700, YieldMPa: 503, DensityGCm3: 2.81, PoissonsRatio: 0.33, SimcoreID: "al_7075_t6"},
		{ID: "1018", Name: "1018 Steel", Ktc: 1870, Krc: 720, Kac: 510, Kte: 40, Kre: 48, Kae: 6, Mc: 0.18, YoungsMPa: 205000, YieldMPa: 370, DensityGCm3: 7.87, PoissonsRatio: 0.29, SimcoreID: "steel_1018"},
		{ID: "4140", Name: "4140 Alloy Steel", Ktc: 2100, Krc: 900, Kac: 620, Kte: 48, Kre: 55, Kae: 7, Mc: 0.20, YoungsMPa: 205000, YieldMPa: 415, DensityGCm3: 7.85, PoissonsRatio: 0.29, SimcoreID: "steel_4140"},
		{ID: "304", Name: "304 Stainless", Ktc: 2170, Krc: 950, Kac: 680, Kte: 55, Kre: 62, Kae: 8, Mc: 0.20, YoungsMPa: 193000, YieldMPa: 215, DensityGCm3: 8.0, PoissonsRatio: 0.29, SimcoreID: "ss_304"},
		{ID: "Ti-6Al-4V", Name: "Ti-6Al-4V", Ktc: 1960, Krc: 1040, Kac: 590, Kte: 45, Kre: 70, Kae: 7, Mc: 0.15, YoungsMPa: 113800, YieldMPa: 880, DensityGCm3: 4.43, PoissonsRatio: 0.342, SimcoreID: "ti_6al_4v"},
	}
}

// Lookup finds a material by Millwright id, short alias, or simcore id.
// Unknown ids return 6061-T6.
func Lookup(id string) Material {
	key := strings.ToLower(strings.TrimSpace(id))
	aliases := map[string]string{
		"":           "6061-T6",
		"al":         "6061-T6",
		"aluminum":   "6061-T6",
		"aluminium":  "6061-T6",
		"6061":       "6061-T6",
		"6061-t6":    "6061-T6",
		"al_6061_t6": "6061-T6",
		"7075":       "7075-T6",
		"7075-t6":    "7075-T6",
		"al_7075_t6": "7075-T6",
		"steel":      "1018",
		"1018":       "1018",
		"steel_1018": "1018",
		"4140":       "4140",
		"steel_4140": "4140",
		"304":        "304",
		"304ss":      "304",
		"stainless":  "304",
		"ss_304":     "304",
		"ti":         "Ti-6Al-4V",
		"ti6al4v":    "Ti-6Al-4V",
		"ti-6al-4v":  "Ti-6Al-4V",
		"ti_6al_4v":  "Ti-6Al-4V",
		"titanium":   "Ti-6Al-4V",
	}
	if canon, ok := aliases[key]; ok {
		key = strings.ToLower(canon)
	}
	for _, m := range Library() {
		if strings.ToLower(m.ID) == key {
			return m
		}
	}
	return Library()[0]
}

// EnrichFromSimcore overwrites elastic and cutting properties from a simcore card.
// Display ID / name stay on the Millwright side. Edge forces are cleared because
// simcore's Altintas cards omit them.
func EnrichFromSimcore(base Material, card simcore.Card) Material {
	base.SimcoreID = card.ID
	base.YoungsMPa = card.YoungsModulusMPa
	base.YieldMPa = card.YieldStrengthMPa
	base.DensityGCm3 = card.DensityGCm3
	base.PoissonsRatio = card.PoissonsRatio
	base.Source = card.Source
	if card.Name != "" {
		base.Name = card.Name
	}
	if cut := card.CNCCutting; cut != nil {
		base.Ktc = cut.KtCMPa
		base.Krc = cut.KrCMPa
		base.Kac = cut.KaCMPa
		base.Mc = cut.Mc
		base.Kte = 0
		base.Kre = 0
		base.Kae = 0
	}
	if disp := simcore.DisplayID(card.ID); disp != "" {
		base.ID = disp
	}
	return base
}

// ResolveMaterial looks up the local card and, when a simcore client is live,
// replaces properties from the shared registry.
func ResolveMaterial(id string, client *simcore.Client) Material {
	mat := Lookup(id)
	if client == nil {
		return mat
	}
	sid := mat.SimcoreID
	if sid == "" {
		sid = simcore.CanonicalSimcoreID(id)
	}
	if sid == "" {
		return mat
	}
	card, err := client.Material(sid)
	if err != nil {
		return mat
	}
	return EnrichFromSimcore(mat, card)
}

// Forces is the cutting load for one block.
type Forces struct {
	Ft             float64
	Fr             float64
	Fa             float64
	AvgResultant   float64
	PeakTransverse float64
	PeakResultant  float64
	TorqueNm       float64
	PowerKW        float64
	PowerHP        float64
	ChipLoad       float64
	MeanChip       float64
	PhiSt          float64
	PhiEx          float64
}

// SpecificShear is the Kienzle specific pressure kc1.1 * h^(-mc), in N/mm^2.
func SpecificShear(kc11, h, mc float64) float64 {
	if h <= 0 || kc11 == 0 {
		return 0
	}
	if math.Abs(mc) < 1e-12 || math.Abs(h-1) < 1e-15 {
		if math.Abs(mc) < 1e-12 {
			return kc11
		}
	}
	return kc11 * math.Pow(h, -mc)
}

// Mill computes revolution-averaged milling forces for a climb cut.
// ae and ap are millimetres, feed is mm/min, diameter is mm.
func Mill(mat Material, diameter, rpm, feed float64, flutes int, ae, ap float64) Forces {
	var f Forces
	if diameter <= 0 || flutes <= 0 || ap <= 0 || ae <= 0 || feed <= 0 {
		return f
	}
	if rpm < 1 {
		rpm = 1
	}
	fz := feed / (rpm * float64(flutes))
	f.ChipLoad = fz
	phiSt, phiEx := immersion(ae, diameter)
	f.PhiSt, f.PhiEx = phiSt, phiEx
	window := phiEx - phiSt
	if window <= 1e-9 {
		return f
	}
	f.MeanChip = fz * (math.Cos(phiSt) - math.Cos(phiEx)) / window
	if f.MeanChip < 0 {
		f.MeanChip = 0
	}
	f.Ft = avgComponent(float64(flutes), ap, fz, mat.Ktc, mat.Kte, mat.Mc, phiSt, phiEx)
	f.Fr = avgComponent(float64(flutes), ap, fz, mat.Krc, mat.Kre, mat.Mc, phiSt, phiEx)
	f.Fa = avgComponent(float64(flutes), ap, fz, mat.Kac, mat.Kae, mat.Mc, phiSt, phiEx)
	f.AvgResultant = math.Hypot(math.Hypot(f.Ft, f.Fr), f.Fa)
	duty := window * float64(flutes) / (2 * math.Pi)
	if duty < 0.08 {
		duty = 0.08
	}
	if duty > 1 {
		duty = 1
	}
	peakScale := 1 / duty
	if peakScale > 2.5 {
		peakScale = 2.5
	}
	f.PeakTransverse = math.Hypot(f.Ft, f.Fr) * peakScale
	f.PeakResultant = math.Hypot(f.PeakTransverse, f.Fa)
	f.TorqueNm = f.Ft * (diameter / 2) / 1000
	omega := rpm * 2 * math.Pi / 60
	f.PowerKW = f.TorqueNm * omega / 1000
	f.PowerHP = f.PowerKW / 0.745699872
	return f
}

// Drill estimates thrust and torque for a twist drill or an axial plunge.
// The torque law T = Ktc * frev * D^2 / 8 (N·mm) is the standard two-lip
// integration of a constant specific force over the drill radius.
func Drill(mat Material, diameter, rpm, feed float64) Forces {
	var f Forces
	if diameter <= 0 || feed <= 0 {
		return f
	}
	if rpm < 1 {
		rpm = 1
	}
	frev := feed / rpm
	f.ChipLoad = frev
	f.MeanChip = frev / 2
	tNmm := mat.Ktc * frev * diameter * diameter / 8
	f.TorqueNm = tNmm / 1000
	f.Fa = mat.Ktc * frev * diameter / 2
	f.Ft = 0
	f.Fr = 0
	// A small transverse component stands in for lip imbalance.
	f.PeakTransverse = 0.1 * f.Fa
	f.AvgResultant = f.Fa
	f.PeakResultant = math.Hypot(f.PeakTransverse, f.Fa)
	omega := rpm * 2 * math.Pi / 60
	f.PowerKW = f.TorqueNm * omega / 1000
	f.PowerHP = f.PowerKW / 0.745699872
	f.PhiSt, f.PhiEx = 0, math.Pi
	return f
}

// DeflectionUM is the Euler-Bernoulli tip deflection of a cantilever cutter.
// The transverse force is applied at mid-engagement, a = L - ap/2.
// With the load at the free end the expression reduces to F L^3 / (3 E I).
func DeflectionUM(forceN, stickOut, diameter, ap, youngMPa float64) float64 {
	if forceN <= 0 || stickOut <= 0 || diameter <= 0 || youngMPa <= 0 {
		return 0
	}
	if ap < 0 {
		ap = 0
	}
	if ap > stickOut {
		ap = stickOut
	}
	a := stickOut - ap/2
	if ap == 0 {
		a = stickOut
	}
	if a < stickOut*0.2 {
		a = stickOut * 0.2
	}
	inertia := math.Pi * math.Pow(diameter, 4) / 64
	deltaMM := forceN * a * a * (3*stickOut - a) / (6 * youngMPa * inertia)
	if deltaMM < 0 {
		return 0
	}
	return deltaMM * 1000
}

// AllowableBendingN is the transverse force that reaches allowMPa at the
// holder face for a round cantilever of the given stick-out.
func AllowableBendingN(allowMPa, diameter, stickOut float64) float64 {
	if allowMPa <= 0 || diameter <= 0 || stickOut <= 0 {
		return 0
	}
	return allowMPa * math.Pi * math.Pow(diameter, 3) / (32 * stickOut)
}

func immersion(ae, diameter float64) (float64, float64) {
	if ae <= 0 || diameter <= 0 {
		return 0, 0
	}
	r := diameter / 2
	if ae > diameter {
		ae = diameter
	}
	arg := 1 - ae/r
	if arg < -1 {
		arg = -1
	}
	if arg > 1 {
		arg = 1
	}
	alpha := math.Acos(arg)
	return math.Pi - alpha, math.Pi
}

func avgComponent(flutes, ap, fz, k, ke, mc, phiSt, phiEx float64) float64 {
	if ap <= 0 || phiEx <= phiSt {
		return 0
	}
	var integ float64
	if math.Abs(mc) < 1e-12 {
		integ = k*fz*(math.Cos(phiSt)-math.Cos(phiEx)) + ke*(phiEx-phiSt)
	} else {
		const n = 64
		dφ := (phiEx - phiSt) / n
		for i := 0; i < n; i++ {
			φ := phiSt + (float64(i)+0.5)*dφ
			h := fz * math.Sin(φ)
			if h < 0 {
				h = 0
			}
			shear := 0.0
			if h > 0 {
				shear = k * math.Pow(h, 1-mc)
			}
			integ += (shear + ke) * dφ
		}
	}
	return flutes * ap * integ / (2 * math.Pi)
}
