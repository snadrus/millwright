// Package gcode parses RS-274 / Fanuc-style programs and expands them into
// tool-tip motions. It is a clean-room interpreter: modal groups, planes,
// units, work offsets, arcs, canned drills, and A/B/C orientation.
package gcode

import (
	"math"
	"strconv"
	"strings"
	"unicode"

	"cncsim/internal/model"
)

// Word is one letter address and its numeric value.
type Word struct {
	Letter byte
	Value  float64
}

// Block is one non-empty program line.
type Block struct {
	Line    int
	Text    string
	Words   []Word
	Comment string
}

// Parse splits a program into blocks. Block-delete lines (leading '/') are
// dropped. Parenthetical and semicolon comments are stripped from the words
// but kept on the block.
func Parse(src string) []Block {
	lines := strings.Split(src, "\n")
	out := make([]Block, 0, len(lines))
	for i, line := range lines {
		line = strings.TrimRight(line, "\r")
		words, comment, deleted := tokenize(line)
		if deleted || (len(words) == 0 && comment == "") {
			continue
		}
		if len(words) == 0 {
			continue
		}
		out = append(out, Block{
			Line:    i + 1,
			Text:    strings.TrimSpace(line),
			Words:   words,
			Comment: comment,
		})
	}
	return out
}

func tokenize(line string) ([]Word, string, bool) {
	var comment strings.Builder
	var words []Word
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i < len(line) && line[i] == '/' {
		return nil, "", true
	}
	for i < len(line) {
		c := line[i]
		switch {
		case c == ' ' || c == '\t' || c == '%':
			i++
		case c == ';':
			if comment.Len() > 0 {
				comment.WriteByte(' ')
			}
			comment.WriteString(strings.TrimSpace(line[i+1:]))
			i = len(line)
		case c == '(':
			j := strings.IndexByte(line[i+1:], ')')
			if j < 0 {
				if comment.Len() > 0 {
					comment.WriteByte(' ')
				}
				comment.WriteString(strings.TrimSpace(line[i+1:]))
				i = len(line)
				break
			}
			if comment.Len() > 0 {
				comment.WriteByte(' ')
			}
			comment.WriteString(strings.TrimSpace(line[i+1 : i+1+j]))
			i = i + 1 + j + 1
		default:
			letter := c
			if letter >= 'a' && letter <= 'z' {
				letter = letter - 'a' + 'A'
			}
			if letter < 'A' || letter > 'Z' {
				i++
				break
			}
			i++
			num, next, ok := parseNumber(line, i)
			if !ok {
				break
			}
			words = append(words, Word{Letter: letter, Value: num})
			i = next
		}
	}
	return words, comment.String(), false
}

func parseNumber(s string, i int) (float64, int, bool) {
	if i >= len(s) {
		return 0, i, false
	}
	start := i
	if s[i] == '+' || s[i] == '-' {
		i++
	}
	digits := false
	for i < len(s) && unicode.IsDigit(rune(s[i])) {
		digits = true
		i++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && unicode.IsDigit(rune(s[i])) {
			digits = true
			i++
		}
	}
	if !digits {
		return 0, start, false
	}
	v, err := strconv.ParseFloat(s[start:i], 64)
	if err != nil {
		return 0, start, false
	}
	return v, i, true
}

// Motion is one expanded move in workpiece millimetres and degrees.
type Motion struct {
	Line      int
	Kind      string
	From      pose
	To        pose
	Feed      float64
	Seconds   float64
	Plane     int
	Center    vec
	Sweep     float64
	RPM       float64
	SpindleOn bool
	SpindleCW bool
	Tool      model.Tool
	Cycle     string
}

type pose = struct {
	X, Y, Z float64
	A, B, C float64
}

type vec = struct{ X, Y, Z float64 }

func (m Motion) FromPose() (x, y, z, a, b, c float64) {
	return m.From.X, m.From.Y, m.From.Z, m.From.A, m.From.B, m.From.C
}

// Length is the tool-tip path length in millimetres.
func (m Motion) Length() float64 {
	switch m.Kind {
	case "rapid", "linear":
		return math.Hypot(m.To.X-m.From.X, math.Hypot(m.To.Y-m.From.Y, m.To.Z-m.From.Z))
	case "arc":
		r := planarRadius(m.Plane, vecToGeom(m.Center), vecToGeom(xyz(m.From)))
		planar := r * math.Abs(m.Sweep)
		_, _, w0 := planeComponents(m.Plane, vecToGeom(xyz(m.From)))
		_, _, w1 := planeComponents(m.Plane, vecToGeom(xyz(m.To)))
		return math.Hypot(planar, w1-w0)
	default:
		return 0
	}
}

// Sample returns tool-tip points along the move, including both ends.
func (m Motion) Sample(chord float64) [][3]float64 {
	if m.Kind != "arc" || math.Abs(m.Sweep) < 1e-9 {
		return [][3]float64{{m.From.X, m.From.Y, m.From.Z}, {m.To.X, m.To.Y, m.To.Z}}
	}
	if chord <= 0 {
		chord = 0.5
	}
	center := vecToGeom(m.Center)
	start := vecToGeom(xyz(m.From))
	r := planarRadius(m.Plane, center, start)
	if r < 1e-9 {
		return [][3]float64{{m.From.X, m.From.Y, m.From.Z}, {m.To.X, m.To.Y, m.To.Z}}
	}
	ratio := chord / (2 * r)
	if ratio > 1 {
		ratio = 1
	}
	dTheta := 2 * math.Asin(ratio)
	if dTheta < 1e-3 {
		dTheta = 1e-3
	}
	n := int(math.Ceil(math.Abs(m.Sweep) / dTheta))
	if n < 1 {
		n = 1
	}
	if n > 720 {
		n = 720
	}
	a0 := planeAngle(m.Plane, center, start)
	_, _, w0 := planeComponents(m.Plane, start)
	_, _, w1 := planeComponents(m.Plane, vecToGeom(xyz(m.To)))
	pts := make([][3]float64, n+1)
	for i := 0; i <= n; i++ {
		frac := float64(i) / float64(n)
		p := pointOnArc(m.Plane, center, r, a0+m.Sweep*frac, w0+(w1-w0)*frac)
		pts[i] = [3]float64{p.X, p.Y, p.Z}
	}
	pts[0] = [3]float64{m.From.X, m.From.Y, m.From.Z}
	pts[n] = [3]float64{m.To.X, m.To.Y, m.To.Z}
	return pts
}
