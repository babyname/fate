package asset

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

// LexiconView is an immutable, read-only in-memory index over one asset version.
// All returned slices are copies so callers cannot mutate the view.
type LexiconView struct {
	version    string
	entries    map[string]Entry
	byModern   map[int][]string
	byElement  map[string][]string
	admissible []string
}

// Open validates an asset against its manifest and builds the read-only view.
func Open(assetPath, manifestPath string) (*LexiconView, Report, error) {
	m, err := LoadManifest(manifestPath)
	if err != nil {
		return nil, Report{}, err
	}
	data, err := os.ReadFile(assetPath)
	if err != nil {
		return nil, Report{}, fmt.Errorf("read asset: %w", err)
	}
	rep, err := Validate(data, m)
	if err != nil {
		return nil, rep, err
	}
	if !rep.Passes {
		return nil, rep, fmt.Errorf("asset gate failed: %v", rep.Violations)
	}
	var entries []Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, rep, fmt.Errorf("decode entries: %w", err)
	}
	return buildView(m.AssetVersion, entries), rep, nil
}

func buildView(version string, entries []Entry) *LexiconView {
	v := &LexiconView{
		version:   version,
		entries:   make(map[string]Entry, len(entries)),
		byModern:  make(map[int][]string),
		byElement: make(map[string][]string),
	}
	for _, e := range entries {
		if _, exists := v.entries[e.Glyph]; exists {
			continue
		}
		v.entries[e.Glyph] = e
		v.byModern[e.Strokes.Modern] = append(v.byModern[e.Strokes.Modern], e.Glyph)
		v.byElement[e.Element] = append(v.byElement[e.Element], e.Glyph)
		if e.Admissible {
			v.admissible = append(v.admissible, e.Glyph)
		}
	}
	sort.Strings(v.admissible)
	return v
}

func (v *LexiconView) Version() string { return v.version }

func (v *LexiconView) Lookup(glyph string) (Entry, bool) {
	e, ok := v.entries[glyph]
	return e, ok
}

func (v *LexiconView) ByModernStrokes(n int) []string {
	return append([]string(nil), v.byModern[n]...)
}

func (v *LexiconView) ByElement(element string) []string {
	return append([]string(nil), v.byElement[element]...)
}

func (v *LexiconView) Admissible() []string {
	return append([]string(nil), v.admissible...)
}

// Restrict returns a derived read-only view whose admissible set is limited to
// the given glyphs. The source view, its version and all record lookups are
// preserved; only the admissible set narrows.
func (v *LexiconView) Restrict(glyphs []string) *LexiconView {
	keep := make(map[string]bool, len(glyphs))
	for _, g := range glyphs {
		keep[g] = true
	}
	derived := &LexiconView{
		version:   v.version,
		entries:   v.entries,
		byModern:  v.byModern,
		byElement: v.byElement,
	}
	for _, g := range v.admissible {
		if keep[g] {
			derived.admissible = append(derived.admissible, g)
		}
	}
	return derived
}
