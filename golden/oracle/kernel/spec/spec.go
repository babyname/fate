// Package spec defines the immutable evaluation specification and the single
// source of truth for aspect weights and default bounds.
package spec

import (
	"fmt"
	"math"
	"sort"
)

const (
	DefaultMinStrokes = 2
	DefaultMaxStrokes = 20
	DefaultMaxEval    = 200000
	DefaultTopK       = 100
	WeightTolerance   = 1e-9
)

// Relaxation is the explicit fallback strategy when no candidate exists.
type Relaxation string

const (
	None     Relaxation = "none"
	Balanced Relaxation = "balanced"
	Wide     Relaxation = "wide"
)

// Weights holds the five aspect weights; their sum must equal 1.
type Weights struct {
	Element    float64 `json:"element"`
	Numerology float64 `json:"numerology"`
	Phonetics  float64 `json:"phonetics"`
	Semantics  float64 `json:"semantics"`
	Zodiac     float64 `json:"zodiac"`
}

func (w Weights) Sum() float64 {
	return w.Element + w.Numerology + w.Phonetics + w.Semantics + w.Zodiac
}

func (w Weights) Valid() bool {
	if w.Element < 0 || w.Numerology < 0 || w.Phonetics < 0 || w.Semantics < 0 || w.Zodiac < 0 {
		return false
	}
	return math.Abs(w.Sum()-1.0) <= WeightTolerance
}

// Specification is immutable. Every With* returns a new value.
type Specification struct {
	weights         Weights
	allowedElements []string
	minStrokes      int
	maxStrokes      int
	maxEvaluations  int
	topK            int
	relaxation      Relaxation
}

// DefaultSpecification is the single default used by every entry point.
func DefaultSpecification() Specification {
	return Specification{
		weights:         Weights{Element: 0.30, Numerology: 0.20, Phonetics: 0.15, Semantics: 0.25, Zodiac: 0.10},
		allowedElements: nil,
		minStrokes:      DefaultMinStrokes,
		maxStrokes:      DefaultMaxStrokes,
		maxEvaluations:  DefaultMaxEval,
		topK:            DefaultTopK,
		relaxation:      None,
	}
}

func (s Specification) Weights() Weights {
	return s.weights
}

func (s Specification) AllowedElements() []string {
	out := append([]string(nil), s.allowedElements...)
	sort.Strings(out)
	return out
}

func (s Specification) StrokeRange() (int, int) { return s.minStrokes, s.maxStrokes }
func (s Specification) MaxEvaluations() int     { return s.maxEvaluations }
func (s Specification) TopK() int               { return s.topK }
func (s Specification) Relaxation() Relaxation  { return s.relaxation }

func (s Specification) WithWeights(w Weights) (Specification, error) {
	if !w.Valid() {
		return Specification{}, fmt.Errorf("weights must be non-negative and sum to 1, got %.9f", w.Sum())
	}
	s.weights = w
	return s, nil
}

func (s Specification) WithStrokeRange(min, max int) (Specification, error) {
	if min < 1 || max < min {
		return Specification{}, fmt.Errorf("invalid stroke range [%d, %d]", min, max)
	}
	s.minStrokes, s.maxStrokes = min, max
	return s, nil
}

func (s Specification) WithAllowedElements(elements ...string) Specification {
	cp := append([]string(nil), elements...)
	sort.Strings(cp)
	s.allowedElements = cp
	return s
}

func (s Specification) WithMaxEvaluations(n int) (Specification, error) {
	if n < 1 {
		return Specification{}, fmt.Errorf("max evaluations must be positive, got %d", n)
	}
	s.maxEvaluations = n
	return s, nil
}

func (s Specification) WithTopK(n int) (Specification, error) {
	if n < 1 {
		return Specification{}, fmt.Errorf("topK must be positive, got %d", n)
	}
	s.topK = n
	return s, nil
}

func (s Specification) WithRelaxation(r Relaxation) (Specification, error) {
	switch r {
	case None, Balanced, Wide:
		s.relaxation = r
		return s, nil
	default:
		return Specification{}, fmt.Errorf("unknown relaxation %q", r)
	}
}
