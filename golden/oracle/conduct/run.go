// Package conduct is the L3 orchestration layer of the v4.y engine.
//
// It resolves explicit requests, bounds evaluation, offers idempotent browsing
// over an immutable Book and holds results temporarily. It performs no IO,
// reads no clock and holds no mutable package-level state.
package conduct

import (
	"fmt"
	"sort"
	"strings"

	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/golden/oracle/kernel"
	"github.com/babyname/fate/v4/golden/oracle/kernel/ledger"
	"github.com/babyname/fate/v4/golden/oracle/kernel/spec"
)

// RunRequest is the explicit, self-contained input for one generation.
// Derived personal attributes are supplied by the caller, never inferred from
// the environment or the system clock.
type RunRequest struct {
	Surname         string              `json:"surname"`
	SurnameStrokes  asset.Strokes       `json:"surname_strokes"`
	FavoredElements []string            `json:"favored_elements,omitempty"`
	ZodiacBranch    string              `json:"zodiac_branch,omitempty"`
	AvoidGlyphs     []string            `json:"avoid_glyphs,omitempty"`
	RequireGlyphs   []string            `json:"require_glyphs,omitempty"`
	ZodiacTaboo     *asset.ZodiacTable  `json:"-"`
	Specification   *spec.Specification `json:"specification,omitempty"`
}

// RunOutcome pairs the immutable Book with an explicit reason when empty.
type RunOutcome struct {
	Book   ledger.Book `json:"book"`
	Reason string      `json:"reason,omitempty"`
}

// Resolve validates the request and returns an immutable Profile together with
// the narrowed read-only lexicon view. It never relaxes constraints silently.
func Resolve(view *asset.LexiconView, req RunRequest) (kernel.Profile, *asset.LexiconView, error) {
	if view == nil {
		return kernel.Profile{}, nil, fmt.Errorf("lexicon view is required")
	}
	surname := strings.TrimSpace(req.Surname)
	if surname == "" {
		return kernel.Profile{}, nil, fmt.Errorf("surname is required")
	}
	available := view.Admissible()
	admissible := make(map[string]bool, len(available))
	for _, g := range available {
		admissible[g] = true
	}

	avoid := glyphSet(req.AvoidGlyphs)
	require := glyphSet(req.RequireGlyphs)
	for g := range require {
		if avoid[g] {
			return kernel.Profile{}, nil, fmt.Errorf("glyph %q is both required and avoided", g)
		}
		if !admissible[g] {
			return kernel.Profile{}, nil, fmt.Errorf("required glyph %q is not admissible in asset %s", g, view.Version())
		}
	}

	allowed := make([]string, 0, len(available))
	for _, g := range available {
		if avoid[g] {
			continue
		}
		if len(require) > 0 && !require[g] {
			continue
		}
		allowed = append(allowed, g)
	}

	profile := kernel.Profile{
		Surname:         surname,
		SurnameStrokes:  req.SurnameStrokes,
		FavoredElements: sortedUnique(req.FavoredElements),
		ZodiacBranch:    strings.TrimSpace(req.ZodiacBranch),
		ZodiacTaboo:     req.ZodiacTaboo,
	}
	return profile, view.Restrict(allowed), nil
}

// Run resolves the request, evaluates candidates under the single specification
// and reports an explicit reason whenever the resulting Book is empty.
func Run(view *asset.LexiconView, req RunRequest) (RunOutcome, error) {
	s := spec.DefaultSpecification()
	if req.Specification != nil {
		s = *req.Specification
	}
	profile, scoped, err := Resolve(view, req)
	if err != nil {
		return RunOutcome{}, err
	}
	book, err := kernel.Evaluate(profile, scoped, s)
	if err != nil {
		return RunOutcome{}, err
	}
	outcome := RunOutcome{Book: book}
	if book.Entries == nil {
		outcome.Book.Entries = []ledger.Entry{}
	}
	if len(book.Entries) == 0 {
		switch {
		case len(scoped.Admissible()) < 2:
			outcome.Reason = "fewer than two admissible glyphs remain after constraints"
		case book.Truncated:
			outcome.Reason = "evaluation budget exhausted without producing candidates"
		default:
			outcome.Reason = "no candidates under the current specification"
		}
	}
	return outcome, nil
}

func glyphSet(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, item := range items {
		g := strings.TrimSpace(item)
		if g != "" {
			out[g] = true
		}
	}
	return out
}

func sortedUnique(items []string) []string {
	set := glyphSet(items)
	out := make([]string, 0, len(set))
	for g := range set {
		out = append(out, g)
	}
	sort.Strings(out)
	return out
}
