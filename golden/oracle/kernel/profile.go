// Package kernel is the pure evaluation core of the v4.y engine.
// It performs no IO, holds no mutable package state and never reads the clock.
package kernel

import (
	"sort"
	"strings"

	"github.com/babyname/fate/v4/asset"
)

// Profile is an immutable input value object. Its derived fields are supplied
// by the caller so that this package remains pure and deterministic.
type Profile struct {
	Surname         string
	SurnameStrokes  asset.Strokes
	FavoredElements []string
	ZodiacBranch    string
	// ZodiacTaboo is an immutable, caller-supplied read-only zodiac glyph table.
	// Nil keeps the pure element-only zodiac aspect.
	ZodiacTaboo *asset.ZodiacTable
}

func (p Profile) Favored() []string {
	out := append([]string(nil), p.FavoredElements...)
	sort.Strings(out)
	return out
}

func (p Profile) Favors(element string) bool {
	for _, e := range p.FavoredElements {
		if strings.TrimSpace(e) == element {
			return true
		}
	}
	return false
}

func (p Profile) WithFavoredElements(elements ...string) Profile {
	p.FavoredElements = append([]string(nil), elements...)
	return p
}
