package simcore

import "strings"

// Millwright display IDs map onto simcore material registry IDs.
var millwrightToSimcore = map[string]string{
	"6061-t6":   "al_6061_t6",
	"6061":      "al_6061_t6",
	"7075-t6":   "al_7075_t6",
	"7075":      "al_7075_t6",
	"1018":      "steel_1018",
	"4140":      "steel_4140",
	"304":       "ss_304",
	"304ss":     "ss_304",
	"ti-6al-4v": "ti_6al_4v",
	"ti6al4v":   "ti_6al_4v",
}

var simcoreToMillwright = map[string]string{
	"al_6061_t6":  "6061-T6",
	"al_7075_t6":  "7075-T6",
	"steel_1018":  "1018",
	"steel_4140":  "4140",
	"ss_304":      "304",
	"ti_6al_4v":   "Ti-6Al-4V",
}

// CanonicalSimcoreID maps a Millwright or simcore material id to the registry id.
// Empty string means the id is not a known CNC metal card.
func CanonicalSimcoreID(id string) string {
	key := strings.ToLower(strings.TrimSpace(id))
	key = strings.ReplaceAll(key, " ", "")
	if canon, ok := millwrightToSimcore[key]; ok {
		return canon
	}
	switch key {
	case "al_6061_t6", "al_7075_t6", "steel_1018", "steel_4140", "ss_304", "ti_6al_4v":
		return key
	case "al", "aluminum", "aluminium":
		return "al_6061_t6"
	case "steel":
		return "steel_1018"
	case "stainless":
		return "ss_304"
	case "ti", "titanium":
		return "ti_6al_4v"
	default:
		return ""
	}
}

// DisplayID returns the Millwright-facing alloy id for a simcore card id.
func DisplayID(simcoreID string) string {
	if id, ok := simcoreToMillwright[simcoreID]; ok {
		return id
	}
	return simcoreID
}
