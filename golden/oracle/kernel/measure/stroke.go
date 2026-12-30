// Package measure holds the single definitions of stroke scale and verdict tiers.
package measure

import "github.com/babyname/fate/v4/asset"

// StrokeScale is the single stroke domain used across construction, evaluation and display.
type StrokeScale int

const (
	Modern StrokeScale = iota
	Traditional
	Classical
)

func (s StrokeScale) Of(st asset.Strokes) int {
	switch s {
	case Modern:
		return st.Modern
	case Traditional:
		return st.Traditional
	case Classical:
		return st.Classical
	default:
		return 0
	}
}

func (s StrokeScale) Label() string {
	switch s {
	case Modern:
		return "modern"
	case Traditional:
		return "traditional"
	case Classical:
		return "classical"
	default:
		return "unknown"
	}
}
