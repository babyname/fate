package asset

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

//go:embed poetry/poetry-origin.json poetry/MANIFEST.json
var poetryFS embed.FS

// PoetryOrigin is one immutable, verifiable classical-poetry citation for a glyph.
type PoetryOrigin struct {
	Char     string `json:"char"`
	Title    string `json:"title"`
	Author   string `json:"author"`
	Dynasty  string `json:"dynasty"`
	Sentence string `json:"sentence"`
	Type     string `json:"type"`
	Source   string `json:"source"`
}

// PoetryTable is a read-only glyph-to-citation index.
type PoetryTable struct {
	version string
	byChar  map[string]PoetryOrigin
}

var (
	embeddedPoetryOnce sync.Once
	embeddedPoetry     *PoetryTable
	embeddedPoetryRep  Report
	embeddedPoetryErr  error
)

// EmbeddedPoetry returns the cached, manifest-verified poetry asset embedded
// with the binary. No runtime network or external file access is performed.
func EmbeddedPoetry() (*PoetryTable, Report, error) {
	embeddedPoetryOnce.Do(func() {
		data, err := poetryFS.ReadFile("poetry/poetry-origin.json")
		if err != nil {
			embeddedPoetryErr = err
			return
		}
		man, err := poetryFS.ReadFile("poetry/MANIFEST.json")
		if err != nil {
			embeddedPoetryErr = err
			return
		}
		embeddedPoetry, embeddedPoetryRep, embeddedPoetryErr = buildPoetryTable(data, man)
	})
	return embeddedPoetry, embeddedPoetryRep, embeddedPoetryErr
}

// OpenPoetry validates an external poetry asset against its manifest.
func OpenPoetry(assetPath, manifestPath string) (*PoetryTable, Report, error) {
	data, err := os.ReadFile(assetPath)
	if err != nil {
		return nil, Report{}, fmt.Errorf("read poetry asset: %w", err)
	}
	man, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, Report{}, fmt.Errorf("read poetry manifest: %w", err)
	}
	return buildPoetryTable(data, man)
}

func buildPoetryTable(data, man []byte) (*PoetryTable, Report, error) {
	m, err := LoadManifestData(man)
	if err != nil {
		return nil, Report{}, err
	}
	rep, err := Validate(data, m)
	if err != nil {
		return nil, rep, err
	}
	if !rep.Passes {
		return nil, rep, fmt.Errorf("poetry asset gate failed: %v", rep.Violations)
	}
	var records []PoetryOrigin
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, rep, fmt.Errorf("decode poetry asset: %w", err)
	}
	t := &PoetryTable{
		version: m.AssetVersion,
		byChar:  make(map[string]PoetryOrigin, len(records)),
	}
	for _, r := range records {
		if r.Char == "" || r.Title == "" || r.Author == "" || r.Sentence == "" {
			return nil, rep, fmt.Errorf("incomplete poetry record: %q", r.Char)
		}
		t.byChar[r.Char] = r
	}
	return t, rep, nil
}

func (t *PoetryTable) Version() string { return t.version }

// Lookup returns the verified citation for one glyph, if any.
func (t *PoetryTable) Lookup(char string) (PoetryOrigin, bool) {
	if t == nil {
		return PoetryOrigin{}, false
	}
	r, ok := t.byChar[char]
	return r, ok
}
