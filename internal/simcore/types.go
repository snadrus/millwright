package simcore

// Card is one material registry entry from simcore (mm / N / MPa units).
type Card struct {
	ID                 string      `json:"id"`
	Name               string      `json:"name"`
	Category           string      `json:"category"`
	Standard           string      `json:"standard"`
	DensityGCm3        float64     `json:"density_g_cm3"`
	YoungsModulusMPa   float64     `json:"youngs_modulus_mpa"`
	PoissonsRatio      float64     `json:"poissons_ratio"`
	YieldStrengthMPa   float64     `json:"yield_strength_mpa"`
	UltimateStrengthMPa float64    `json:"ultimate_strength_mpa"`
	CNCCutting         *CNCCutting `json:"cnc_cutting,omitempty"`
	Source             string      `json:"source"`
	SchemaVersion      string      `json:"schema_version"`
}

// CNCCutting holds Kienzle / Altintas coefficients on a metal card.
type CNCCutting struct {
	Kc11MPa    float64 `json:"kc1_1_mpa"`
	Mc         float64 `json:"mc"`
	KtCMPa     float64 `json:"kt_c_mpa"`
	KrCMPa     float64 `json:"kr_c_mpa"`
	KaCMPa     float64 `json:"ka_c_mpa"`
	KrOverKt   float64 `json:"kr_over_kt"`
	KaOverKt   float64 `json:"ka_over_kt"`
	VcMPerMin  float64 `json:"vc_m_per_min"`
	FzMM       float64 `json:"fz_mm"`
	RakeDeg    float64 `json:"rake_deg"`
}

// Mesh is a triangle mesh in millimetres for BVH clearance queries.
type Mesh struct {
	Vertices  [][3]float64
	Triangles [][3]uint32
}

// ClearanceResult is the JSON-RPC clearance response.
type ClearanceResult struct {
	Clash       bool       `json:"clash"`
	DistanceMM  float64    `json:"distance_mm"`
	PointAMM    [3]float64 `json:"point_a_mm"`
	PointBMM    [3]float64 `json:"point_b_mm"`
	TagA        int        `json:"tag_a"`
	TagB        int        `json:"tag_b"`
}

// StudyResult is the envelope returned by method "run".
type StudyResult struct {
	SchemaVersion string         `json:"schema_version"`
	StudyType     string         `json:"study_type"`
	Status        string         `json:"status"`
	LimitReached  bool           `json:"limit_reached"`
	Clash         bool           `json:"clash"`
	Messages      []string       `json:"messages"`
	Result        map[string]any `json:"result"`
}

// Engine names reported in verification output.
const (
	EngineSimcore  = "simcore"
	EngineFallback = "go"
)
