package kernel

import (
	"fmt"
	"math"
	"sort"

	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/golden/oracle/kernel/aspects"
	"github.com/babyname/fate/v4/golden/oracle/kernel/ledger"
	"github.com/babyname/fate/v4/golden/oracle/kernel/measure"
	"github.com/babyname/fate/v4/golden/oracle/kernel/spec"
)

// StrokeDomain is the single stroke scale used by the entire evaluation core.
const StrokeDomain = measure.Modern

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

// Evaluate is a pure, deterministic, bounded function from Profile, LexiconView
// and Specification to an immutable Book. It has no IO, clock or global state.
func Evaluate(p Profile, view *asset.LexiconView, s spec.Specification) (ledger.Book, error) {
	if p.Surname == "" {
		return ledger.Book{}, fmt.Errorf("surname is required")
	}
	if view == nil {
		return ledger.Book{}, fmt.Errorf("lexicon view is required")
	}
	w := s.Weights()
	if !w.Valid() {
		return ledger.Book{}, fmt.Errorf("invalid specification weights")
	}
	minStroke, maxStroke := s.StrokeRange()
	favored := p.Favored()
	allowed := s.AllowedElements()
	activeRelaxation := s.Relaxation()

	pool := selectPool(view, minStroke, maxStroke, allowed)
	if len(pool) < 2 && activeRelaxation != spec.None {
		if activeRelaxation == spec.Balanced {
			pool = selectPool(view, minStroke, maxStroke, nil)
		} else {
			pool = selectPool(view, 1, 64, nil)
		}
	} else if len(pool) < 2 {
		activeRelaxation = spec.None
	}

	book := ledger.Book{
		AssetVersion: view.Version(),
		Surname:      p.Surname,
		Entries:      []ledger.Entry{},
		Relaxation:   string(activeRelaxation),
	}
	if len(pool) < 2 {
		return book, nil
	}

	budget := s.MaxEvaluations()
	evaluated := 0
	for i, c1 := range pool {
		for j, c2 := range pool {
			if i == j {
				continue
			}
			if evaluated >= budget {
				book.Truncated = true
				break
			}
			evaluated++
			book.Entries = append(book.Entries, makeEntry(p, view, s, favored, c1, c2))
		}
		if book.Truncated {
			break
		}
	}
	book.EvaluatedCount = evaluated

	sort.Slice(book.Entries, func(i, j int) bool {
		a, b := book.Entries[i], book.Entries[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.Glyph1 != b.Glyph1 {
			return a.Glyph1 < b.Glyph1
		}
		return a.Glyph2 < b.Glyph2
	})
	if len(book.Entries) > s.TopK() {
		book.Entries = append([]ledger.Entry(nil), book.Entries[:s.TopK()]...)
	}
	return book, nil
}

func selectPool(view *asset.LexiconView, minStroke, maxStroke int, allowed []string) []asset.Entry {
	glyphs := view.Admissible()
	allowedSet := make(map[string]bool, len(allowed))
	for _, e := range allowed {
		allowedSet[e] = true
	}
	out := make([]asset.Entry, 0, len(glyphs))
	for _, g := range glyphs {
		e, ok := view.Lookup(g)
		if !ok {
			continue
		}
		n := StrokeDomain.Of(e.Strokes)
		if n < minStroke || n > maxStroke {
			continue
		}
		if len(allowedSet) > 0 && !allowedSet[e.Element] {
			continue
		}
		out = append(out, e)
	}
	return out
}

func makeEntry(p Profile, view *asset.LexiconView, s spec.Specification,
	favored []string, c1, c2 asset.Entry) ledger.Entry {
	w := s.Weights()
	results := []aspects.Result{
		aspects.Element(favored, c1, c2),
		aspects.Numerology(StrokeDomain, p.SurnameStrokes, c1, c2),
		aspects.Phonetics(c1, c2),
		aspects.Semantics(c1, c2),
		aspects.Zodiac(p.ZodiacBranch, c1, c2, p.ZodiacTaboo),
	}
	for i := range results {
		results[i].Score = round4(results[i].Score)
	}
	total := 0.0
	for _, r := range results {
		var weight float64
		switch r.Name {
		case "element":
			weight = w.Element
		case "numerology":
			weight = w.Numerology
		case "phonetics":
			weight = w.Phonetics
		case "semantics":
			weight = w.Semantics
		case "zodiac":
			weight = w.Zodiac
		}
		total += r.Score * weight
	}
	total = round4(total)
	return ledger.Entry{
		Surname: p.Surname,
		Glyph1:  c1.Glyph,
		Glyph2:  c2.Glyph,
		Score:   total,
		Ledger: ledger.ScoreLedger{
			Aspects: results,
			Total:   total,
			Citations: []ledger.Citation{
				{Glyph: c1.Glyph, Source: view.Version() + "#" + c1.Glyph},
				{Glyph: c2.Glyph, Source: view.Version() + "#" + c2.Glyph},
			},
		},
	}
}
