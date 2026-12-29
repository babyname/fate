package asset

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEmbeddedPoetryMatchesFile(t *testing.T) {
	table, rep, err := EmbeddedPoetry()
	if err != nil || !rep.Passes {
		t.Fatalf("embedded poetry failed: err=%v rep=%+v", err, rep)
	}
	if table.Version() != "poetry-origin-1" {
		t.Fatalf("unexpected version: %s", table.Version())
	}
	for _, glyph := range []string{"虹", "仪", "安", "远"} {
		origin, ok := table.Lookup(glyph)
		if !ok || origin.Title == "" || origin.Author == "" || origin.Dynasty == "" || origin.Sentence == "" {
			t.Fatalf("missing citation for %q: %+v", glyph, origin)
		}
	}
}

func TestOpenPoetryRejectsTamper(t *testing.T) {
	dir := t.TempDir()
	data, err := poetryFS.ReadFile("poetry/poetry-origin.json")
	if err != nil {
		t.Fatal(err)
	}
	man, err := poetryFS.ReadFile("poetry/MANIFEST.json")
	if err != nil {
		t.Fatal(err)
	}
	dataPath := filepath.Join(dir, "poetry-origin.json")
	manPath := filepath.Join(dir, "MANIFEST.json")
	if err := os.WriteFile(dataPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manPath, man, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := OpenPoetry(dataPath, manPath); err != nil {
		t.Fatalf("valid asset rejected: %v", err)
	}
	tampered := append([]byte(nil), data...)
	tampered[0] = ' '
	if err := os.WriteFile(dataPath, tampered, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := OpenPoetry(dataPath, manPath); err == nil {
		t.Fatal("tampered poetry asset accepted")
	}
}
