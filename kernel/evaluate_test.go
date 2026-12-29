package kernel

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/kernel/spec"
)

func goldenView(t *testing.T) *asset.LexiconView {
	t.Helper()
	v, _, err := asset.Open(
		filepath.Join("..", "asset", "testdata", "lexicon-golden.json"),
		filepath.Join("..", "asset", "testdata", "MANIFEST.json"),
	)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func fixedProfile() Profile {
	return Profile{
		Surname:         "林",
		SurnameStrokes:  asset.Strokes{Modern: 8, Traditional: 8, Classical: 8},
		FavoredElements: []string{"水", "木"},
		ZodiacBranch:    "亥",
	}
}

func TestEvaluateDeterministicGolden(t *testing.T) {
	view := goldenView(t)
	book, err := Evaluate(fixedProfile(), view, spec.DefaultSpecification())
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.MarshalIndent(book, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	gp := filepath.Join("testdata", "golden.json")
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(gp, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(gp)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("deterministic golden mismatch\ngot:\n%s\nwant:\n%s", got, want)
	}
	// Repeated evaluation must be byte-identical.
	again, err := Evaluate(fixedProfile(), view, spec.DefaultSpecification())
	if err != nil {
		t.Fatal(err)
	}
	got2, _ := json.MarshalIndent(again, "", "  ")
	if !bytes.Equal(got, got2) {
		t.Fatal("two evaluations produced different bytes")
	}
}

func TestEvaluateBoundedAndTruncated(t *testing.T) {
	view := goldenView(t)
	s, err := spec.DefaultSpecification().WithMaxEvaluations(5)
	if err != nil {
		t.Fatal(err)
	}
	book, err := Evaluate(fixedProfile(), view, s)
	if err != nil {
		t.Fatal(err)
	}
	if book.EvaluatedCount != 5 || !book.Truncated || len(book.Entries) != 5 {
		t.Fatalf("budget not enforced: %+v", book)
	}
	for i := 1; i < len(book.Entries); i++ {
		if book.Entries[i].Score > book.Entries[i-1].Score {
			t.Fatal("entries not sorted descending")
		}
	}
}

func TestEvaluateEmptyIsArrayAndNoSilentRelaxation(t *testing.T) {
	view := goldenView(t)
	s, err := spec.DefaultSpecification().WithStrokeRange(1, 2)
	if err != nil {
		t.Fatal(err)
	}
	book, err := Evaluate(fixedProfile(), view, s)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(book)
	if !strings.Contains(string(raw), `"entries":[]`) {
		t.Fatalf("entries should be [] not null: %s", raw)
	}
	if book.Relaxation != "none" || book.Truncated {
		t.Fatalf("unexpected relaxation/truncation: %+v", book)
	}
}

func TestEvaluateExplicitRelaxation(t *testing.T) {
	view := goldenView(t)
	s0 := spec.DefaultSpecification().WithAllowedElements("不存在的五行")
	book0, err := Evaluate(fixedProfile(), view, s0)
	if err != nil {
		t.Fatal(err)
	}
	if len(book0.Entries) != 0 || book0.Relaxation != "none" {
		t.Fatalf("expected empty with none relaxation: %+v", book0)
	}
	s1, err := s0.WithRelaxation(spec.Wide)
	if err != nil {
		t.Fatal(err)
	}
	book1, err := Evaluate(fixedProfile(), view, s1)
	if err != nil {
		t.Fatal(err)
	}
	if len(book1.Entries) == 0 || book1.Relaxation != "wide" {
		t.Fatalf("expected explicit wide relaxation: %+v", book1)
	}
}

func TestScoreLedgerConsistencyAndCitations(t *testing.T) {
	view := goldenView(t)
	book, err := Evaluate(fixedProfile(), view, spec.DefaultSpecification())
	if err != nil {
		t.Fatal(err)
	}
	w := spec.DefaultSpecification().Weights()
	for _, e := range book.Entries {
		if len(e.Ledger.Aspects) != 5 || len(e.Ledger.Citations) != 2 {
			t.Fatalf("incomplete ledger: %+v", e.Ledger)
		}
		sum := 0.0
		for _, a := range e.Ledger.Aspects {
			var wv float64
			switch a.Name {
			case "element":
				wv = w.Element
			case "numerology":
				wv = w.Numerology
			case "phonetics":
				wv = w.Phonetics
			case "semantics":
				wv = w.Semantics
			case "zodiac":
				wv = w.Zodiac
			default:
				t.Fatalf("unknown aspect %q", a.Name)
			}
			sum += a.Score * wv
		}
		if round4(sum) != e.Ledger.Total || e.Score != e.Ledger.Total {
			t.Fatalf("total mismatch: sum=%.4f ledger=%.4f entry=%.4f", sum, e.Ledger.Total, e.Score)
		}
		for _, c := range e.Ledger.Citations {
			if _, ok := view.Lookup(c.Glyph); !ok {
				t.Fatalf("unresolvable citation: %+v", c)
			}
		}
	}
}

func TestSpecificationImmutability(t *testing.T) {
	s0 := spec.DefaultSpecification()
	s1, err := s0.WithMaxEvaluations(10)
	if err != nil {
		t.Fatal(err)
	}
	if s0.MaxEvaluations() == s1.MaxEvaluations() {
		t.Fatal("WithMaxEvaluations mutated the original specification")
	}
	w := s0.Weights()
	w.Element = 0.99
	if s0.Weights().Element == 0.99 {
		t.Fatal("Weights accessor leaked internal state")
	}
}
