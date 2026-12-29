package sdk

import (
	"path/filepath"
	"testing"

	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/conduct"
)

func TestEngineSubmitBrowseAndCancel(t *testing.T) {
	view, _, err := asset.Open(
		filepath.Join("..", "..", "asset", "testdata", "lexicon-golden.json"),
		filepath.Join("..", "..", "asset", "testdata", "MANIFEST.json"),
	)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := NewDefaultEngine(view)
	if err != nil {
		t.Fatal(err)
	}
	if engine.AssetVersion() != "lexicon-golden-1" {
		t.Fatalf("unexpected asset version: %s", engine.AssetVersion())
	}
	req := conduct.RunRequest{
		Surname:        "林",
		SurnameStrokes: asset.Strokes{Modern: 8, Traditional: 8, Classical: 8},
		ZodiacBranch:   "寅",
	}
	id, outcome, err := engine.Submit(0, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(outcome.Book.Entries) == 0 {
		t.Fatal("expected non-empty candidates")
	}
	status, ok := engine.Status(id, 0)
	if !ok || status.Status != "ready" || status.EvaluatedCount != outcome.Book.EvaluatedCount {
		t.Fatalf("unexpected status: %+v", status)
	}
	page, err := engine.Page(id, 0, 1, 3)
	if err != nil || len(page.Items) != 3 {
		t.Fatalf("unexpected page: %+v, err=%v", page, err)
	}
	win, err := engine.Window(id, 0, "", 3)
	if err != nil || len(win.Items) != 3 {
		t.Fatalf("unexpected window: %+v, err=%v", win, err)
	}
	if _, ok := engine.Lexicon("林"); !ok {
		t.Fatal("expected to resolve glyph 林")
	}
	if !engine.Cancel(id, 0) {
		t.Fatal("cancel failed")
	}
	if _, ok := engine.Status(id, 0); ok {
		t.Fatal("canceled id should not be readable")
	}
	if _, ok := engine.Status(id, DefaultTTL+1); ok {
		t.Fatal("canceled id should remain unreadable")
	}
}
