// Package aspects implements the five independent evaluation facets.
// Each facet returns a score in [0, 100] and a deterministic reason.
package aspects

// Result is one immutable facet outcome; score and reason are produced together.
type Result struct {
	Name   string  `json:"name"`
	Score  float64 `json:"score"`
	Reason string  `json:"reason"`
}

func clamp(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
