package asset

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func goldenPaths(t *testing.T) (string, string) {
	t.Helper()
	return filepath.Join("..", "golden", "oracle", "testdata", "lexicon-golden.json"),
		filepath.Join("..", "golden", "oracle", "testdata", "MANIFEST.json")
}

func TestValidateGoldenPasses(t *testing.T) {
	assetPath, manifestPath := goldenPaths(t)
	v, rep, err := Open(assetPath, manifestPath)
	if err != nil {
		t.Fatalf("Open() error = %v, report = %+v", err, rep)
	}
	if !rep.Passes || rep.RecordCount != 12 || v.Version() != "lexicon-golden-1" {
		t.Fatalf("unexpected report/version: %+v", rep)
	}
	if len(rep.Fields) != 9 {
		t.Fatalf("expected 9 measured fields, got %d", len(rep.Fields))
	}
}

func TestValidateDetectsChecksumDrift(t *testing.T) {
	assetPath, manifestPath := goldenPaths(t)
	m, err := LoadManifest(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(assetPath)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Validate(append(data, '\n'), m)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Passes || !strings.Contains(strings.Join(rep.Violations, ";"), "sha256 mismatch") {
		t.Fatalf("checksum drift not detected: %+v", rep)
	}
}

func TestValidateDetectsFillRateBelowFloor(t *testing.T) {
	assetPath, manifestPath := goldenPaths(t)
	m, err := LoadManifest(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(assetPath)
	if err != nil {
		t.Fatal(err)
	}
	var entries []map[string]any
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	entries[0]["sense"] = ""
	patched, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(patched)
	m.SHA256 = hex.EncodeToString(sum[:])
	rep, err := Validate(patched, m)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Passes {
		t.Fatal("expected fill-rate gate to fail")
	}
	found := false
	for _, v := range rep.Violations {
		if strings.Contains(v, "fill_rate sense") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected sense fill_rate violation, got %v", rep.Violations)
	}
}

func TestOpenBuildsReadOnlyView(t *testing.T) {
	assetPath, manifestPath := goldenPaths(t)
	v, _, err := Open(assetPath, manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := v.Lookup("宁")
	if !ok || entry.Strokes.Traditional != 14 || entry.Element != "火" {
		t.Fatalf("unexpected lookup result: %+v, ok=%v", entry, ok)
	}
	byStrokes := v.ByModernStrokes(11)
	if len(byStrokes) != 3 {
		t.Fatalf("expected 3 chars with 11 modern strokes, got %v", byStrokes)
	}
	byStrokes[0] = "MUTATED"
	if v.ByModernStrokes(11)[0] == "MUTATED" {
		t.Fatal("view leaked internal slice")
	}
	els := v.ByElement("水")
	if len(els) != 2 {
		t.Fatalf("expected 2 water chars, got %v", els)
	}
	adm := v.Admissible()
	want := []string{"夕", "宁", "安", "明", "林", "梓", "涵", "清", "然", "瑶", "禾", "辰"}
	if len(adm) != len(want) {
		t.Fatalf("unexpected admissible count: %v", adm)
	}
	for i := range want {
		if adm[i] != want[i] {
			t.Fatalf("admissible[%d] = %q, want %q", i, adm[i], want[i])
		}
	}
}

func TestOpenRejectsFailedGate(t *testing.T) {
	dir := t.TempDir()
	assetPath := filepath.Join(dir, "broken.json")
	manifestPath := filepath.Join(dir, "MANIFEST.json")
	if err := os.WriteFile(assetPath, []byte(`[{"glyph":"安"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	m := `{"asset_version":"broken-1","record_count":1,"sha256":"` +
		func() string { s := sha256.Sum256([]byte(`[{"glyph":"安"}]`)); return hex.EncodeToString(s[:]) }() +
		`","field_floors":{"sense":1.0}}`
	if err := os.WriteFile(manifestPath, []byte(m), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Open(assetPath, manifestPath); err == nil {
		t.Fatal("expected Open to reject failed gate")
	}
}
