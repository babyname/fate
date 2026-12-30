package spec

import "testing"

func TestWeightsMustSumToOne(t *testing.T) {
	d := DefaultSpecification()
	if !d.Weights().Valid() {
		t.Fatal("default weights invalid")
	}
	if _, err := d.WithWeights(Weights{Element: 0.5}); err == nil {
		t.Fatal("expected invalid weights to be rejected")
	}
	ok := Weights{Element: 0.2, Numerology: 0.2, Phonetics: 0.2, Semantics: 0.2, Zodiac: 0.2}
	if !ok.Valid() {
		t.Fatal("expected normalized weights to be valid")
	}
}

func TestImmutableOptions(t *testing.T) {
	d := DefaultSpecification()
	if _, err := d.WithStrokeRange(5, 3); err == nil {
		t.Fatal("expected invalid range to be rejected")
	}
	if _, err := d.WithRelaxation("unknown"); err == nil {
		t.Fatal("expected unknown relaxation to be rejected")
	}
	e := d.WithAllowedElements("水", "木")
	if len(d.AllowedElements()) != 0 || len(e.AllowedElements()) != 2 {
		t.Fatal("WithAllowedElements mutated original")
	}
	if e.AllowedElements()[0] != "木" {
		t.Fatal("allowed elements should be sorted")
	}
}
