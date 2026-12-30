// Package sdk is the program-library entry point of the v4.y engine.
// It binds an immutable lexicon view, a single evaluation specification and a
// bounded result ledger, and delegates all computation to conduct.
package sdk

import (
	"fmt"

	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/golden/oracle/conduct"
	"github.com/babyname/fate/v4/golden/oracle/kernel/spec"
)

const (
	DefaultMaxLive = 64
	DefaultTTL     = 600
)

// Engine is the shared facade used by every adapter.
type Engine struct {
	view        *asset.LexiconView
	spec        spec.Specification
	store       *conduct.Store
	zodiacTaboo *asset.ZodiacTable
}

// NewEngine binds an explicit specification and result ledger capacity.
func NewEngine(view *asset.LexiconView, s spec.Specification, maxLive int, ttl int64) (*Engine, error) {
	if view == nil {
		return nil, fmt.Errorf("lexicon view is required")
	}
	store, err := conduct.NewStore(maxLive, ttl)
	if err != nil {
		return nil, err
	}
	taboo, _, err := asset.EmbeddedZodiac()
	if err != nil {
		return nil, err
	}
	return &Engine{view: view, spec: s, store: store, zodiacTaboo: taboo}, nil
}

// ZodiacTabooVersion returns the version of the embedded zodiac asset.
func (e *Engine) ZodiacTabooVersion() string {
	if e.zodiacTaboo == nil {
		return ""
	}
	return e.zodiacTaboo.Version()
}

// NewDefaultEngine uses the single default specification from the core.
func NewDefaultEngine(view *asset.LexiconView) (*Engine, error) {
	return NewEngine(view, spec.DefaultSpecification(), DefaultMaxLive, DefaultTTL)
}

func (e *Engine) AssetVersion() string { return e.view.Version() }

func (e *Engine) Specification() spec.Specification { return e.spec }

// Run evaluates one request without storing the result.
func (e *Engine) Run(req conduct.RunRequest) (conduct.RunOutcome, error) {
	if req.Specification == nil {
		s := e.spec
		req.Specification = &s
	}
	if req.ZodiacTaboo == nil {
		req.ZodiacTaboo = e.zodiacTaboo
	}
	return conduct.Run(e.view, req)
}

// Submit evaluates one request and stores the outcome for browsing.
func (e *Engine) Submit(now int64, req conduct.RunRequest) (string, conduct.RunOutcome, error) {
	outcome, err := e.Run(req)
	if err != nil {
		return "", conduct.RunOutcome{}, err
	}
	id, err := e.store.Put(now, outcome)
	return id, outcome, err
}

func (e *Engine) Status(id string, now int64) (conduct.Status, bool) {
	return e.store.Status(id, now)
}

func (e *Engine) Page(id string, now int64, page, size int) (conduct.Page, error) {
	outcome, ok := e.store.Get(id, now)
	if !ok {
		return conduct.Page{}, fmt.Errorf("namebook %q not found or expired", id)
	}
	return conduct.PageOf(outcome.Book, page, size)
}

func (e *Engine) Window(id string, now int64, cursor string, limit int) (conduct.Window, error) {
	outcome, ok := e.store.Get(id, now)
	if !ok {
		return conduct.Window{}, fmt.Errorf("namebook %q not found or expired", id)
	}
	return conduct.WindowOf(outcome.Book, cursor, limit)
}

func (e *Engine) Cancel(id string, now int64) bool {
	return e.store.Cancel(id, now)
}

func (e *Engine) Lexicon(glyph string) (asset.Entry, bool) {
	return e.view.Lookup(glyph)
}
