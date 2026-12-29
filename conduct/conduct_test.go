package conduct

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/kernel/spec"
)

func openGolden(t *testing.T) *asset.LexiconView {
	t.Helper()
	view, _, err := asset.Open(
		filepath.Join("..", "asset", "testdata", "lexicon-golden.json"),
		filepath.Join("..", "asset", "testdata", "MANIFEST.json"),
	)
	if err != nil {
		t.Fatalf("open golden asset: %v", err)
	}
	return view
}

func baseRequest() RunRequest {
	return RunRequest{
		Surname:        "林",
		SurnameStrokes: asset.Strokes{Modern: 8, Traditional: 8, Classical: 8},
		ZodiacBranch:   "寅",
	}
}

func TestRunDeterministicAndBounded(t *testing.T) {
	view := openGolden(t)
	s, err := spec.DefaultSpecification().WithMaxEvaluations(24)
	if err != nil {
		t.Fatal(err)
	}
	s, err = s.WithTopK(50)
	if err != nil {
		t.Fatal(err)
	}
	req := baseRequest()
	req.Specification = &s

	first, err := Run(view, req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Run(view, req)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(first)
	b, _ := json.Marshal(second)
	if string(a) != string(b) {
		t.Fatal("identical input produced different serialized outcomes")
	}
	if first.Book.EvaluatedCount != 24 || !first.Book.Truncated {
		t.Fatalf("expected bounded truncation at 24, got %+v", Observe(first.Book))
	}
	if len(first.Book.Entries) != 24 {
		t.Fatalf("expected 24 entries, got %d", len(first.Book.Entries))
	}
	for i, e := range first.Book.Entries {
		if e.Surname != "林" || e.Glyph1 == e.Glyph2 {
			t.Fatalf("invalid entry[%d]: %+v", i, e)
		}
		if e.Score != e.Ledger.Total {
			t.Fatalf("entry[%d] score mismatch: %+v", i, e)
		}
	}
	if i, j := first.Book.Entries[0], first.Book.Entries[1]; i.Score < j.Score {
		t.Fatal("entries are not sorted by score descending")
	}
}

func TestRunConstraintsAndEmptyReason(t *testing.T) {
	view := openGolden(t)
	req := baseRequest()
	req.AvoidGlyphs = []string{"安", "明"}
	outcome, err := Run(view, req)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range outcome.Book.Entries {
		if e.Glyph1 == "安" || e.Glyph1 == "明" || e.Glyph2 == "安" || e.Glyph2 == "明" {
			t.Fatalf("avoid constraint violated: %+v", e)
		}
	}

	req.RequireGlyphs = []string{"梓"}
	outcome, err = Run(view, req)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range outcome.Book.Entries {
		if e.Glyph1 != "梓" && e.Glyph2 != "梓" {
			t.Fatalf("require constraint violated: %+v", e)
		}
	}

	conflict := baseRequest()
	conflict.AvoidGlyphs = []string{"安"}
	conflict.RequireGlyphs = []string{"安"}
	if _, err := Run(view, conflict); err == nil || !strings.Contains(err.Error(), "both required and avoided") {
		t.Fatalf("expected explicit conflict error, got %v", err)
	}

	missing := baseRequest()
	missing.RequireGlyphs = []string{"𠮷"}
	if _, err := Run(view, missing); err == nil || !strings.Contains(err.Error(), "not admissible") {
		t.Fatalf("expected explicit missing glyph error, got %v", err)
	}

	noStroke := baseRequest()
	s, err := spec.DefaultSpecification().WithStrokeRange(30, 40)
	if err != nil {
		t.Fatal(err)
	}
	noStroke.Specification = &s
	empty, err := Run(view, noStroke)
	if err != nil {
		t.Fatal(err)
	}
	if len(empty.Book.Entries) != 0 || empty.Reason == "" {
		t.Fatalf("expected explicit empty reason, got %+v", empty)
	}
	if empty.Book.Entries == nil {
		t.Fatal("empty entries must be an array, not null")
	}
}

func TestPageOfIdempotentAndNeverNull(t *testing.T) {
	view := openGolden(t)
	s, _ := spec.DefaultSpecification().WithMaxEvaluations(12)
	s, _ = s.WithTopK(50)
	req := baseRequest()
	req.Specification = &s
	outcome, err := Run(view, req)
	if err != nil {
		t.Fatal(err)
	}
	book := outcome.Book
	p1, err := PageOf(book, 1, 5)
	if err != nil {
		t.Fatal(err)
	}
	p1Again, _ := PageOf(book, 1, 5)
	a, _ := json.Marshal(p1)
	b, _ := json.Marshal(p1Again)
	if string(a) != string(b) || len(p1.Items) != 5 || p1.Total != 12 || !p1.HasMore {
		t.Fatalf("unexpected first page: %+v", p1)
	}
	last, _ := PageOf(book, 3, 5)
	if len(last.Items) != 2 || last.HasMore {
		t.Fatalf("unexpected last page: %+v", last)
	}
	beyond, _ := PageOf(book, 99, 5)
	raw, _ := json.Marshal(beyond)
	if len(beyond.Items) != 0 || beyond.HasMore || !strings.Contains(string(raw), `"items":[]`) {
		t.Fatalf("out-of-range page must serialize empty array: %s", raw)
	}
	if _, err := PageOf(book, 0, 5); err == nil {
		t.Fatal("expected error for zero page")
	}
}

func TestWindowCursorExhaustion(t *testing.T) {
	view := openGolden(t)
	s, _ := spec.DefaultSpecification().WithMaxEvaluations(9)
	s, _ = s.WithTopK(50)
	req := baseRequest()
	req.Specification = &s
	outcome, err := Run(view, req)
	if err != nil {
		t.Fatal(err)
	}
	book := outcome.Book

	var collected []string
	cursor := ""
	for {
		w, err := WindowOf(book, cursor, 4)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range w.Items {
			collected = append(collected, e.Glyph1+e.Glyph2)
		}
		if w.Exhausted {
			// One more call at the end cursor must yield an empty array and
			// the explicit exhausted marker, never null.
			tail, err := WindowOf(book, w.NextCursor, 4)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(tail)
			if !tail.Exhausted || !strings.Contains(string(raw), `"items":[]`) {
				t.Fatalf("exhausted cursor must yield empty array: %s", raw)
			}
			break
		}
		cursor = w.NextCursor
	}
	if len(collected) != len(book.Entries) {
		t.Fatalf("cursor walk collected %d of %d entries", len(collected), len(book.Entries))
	}
	if i, j := book.Entries[0], book.Entries[1]; collected[0] == i.Glyph1+i.Glyph2 && collected[1] == j.Glyph1+j.Glyph2 {
		// order confirmed for first two entries
	} else {
		t.Fatal("cursor order differs from book order")
	}
	if _, err := WindowOf(book, "bad", 4); err == nil {
		t.Fatal("expected error for malformed cursor")
	}
	if _, err := WindowOf(book, "w1:999", 4); err == nil {
		t.Fatal("expected error for out-of-range cursor")
	}
	if _, err := WindowOf(book, "", 0); err == nil {
		t.Fatal("expected error for zero limit")
	}
}

func TestStoreTTL(t *testing.T) {
	store, err := NewStore(4, 10)
	if err != nil {
		t.Fatal(err)
	}
	id, err := store.Put(100, RunOutcome{Reason: "first"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Get(id, 109); !ok {
		t.Fatal("expected outcome to be live before TTL")
	}
	// Reads must never extend TTL or mutate state.
	for i := 0; i < 3; i++ {
		if _, ok := store.Get(id, 110); ok {
			t.Fatal("expired outcome must not be readable")
		}
	}
	if st, ok := store.Status(id, 105); !ok || st.Status != "ready" {
		t.Fatalf("unexpected status before expiry: %+v", st)
	}
	if _, err := NewStore(0, 10); err == nil {
		t.Fatal("expected error for zero capacity")
	}
}

func TestStoreCapacityAndCancel(t *testing.T) {
	store, err := NewStore(2, 100)
	if err != nil {
		t.Fatal(err)
	}
	id1, err := store.Put(100, RunOutcome{Reason: "first"})
	if err != nil {
		t.Fatal(err)
	}
	id2, _ := store.Put(101, RunOutcome{Reason: "second"})
	id3, _ := store.Put(102, RunOutcome{Reason: "third"})
	if store.Len(102) != 2 {
		t.Fatalf("expected 2 live entries, got %d", store.Len(102))
	}
	if _, ok := store.Get(id1, 102); ok {
		t.Fatal("oldest live entry should have been evicted")
	}
	if _, ok := store.Get(id2, 102); !ok || !store.Cancel(id2, 102) || store.Cancel(id2, 102) {
		t.Fatal("cancel should succeed exactly once on a live entry")
	}
	if _, ok := store.Get(id2, 102); ok {
		t.Fatal("canceled outcome must not be readable")
	}
	if _, ok := store.Get(id3, 102); !ok {
		t.Fatal("unrelated entry must remain readable")
	}
}
