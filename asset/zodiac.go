package asset

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

//go:embed zodiac/zodiac-taboo.json zodiac/MANIFEST.json
var zodiacFS embed.FS

// ZodiacRecord is one immutable entry of the versioned zodiac taboo asset.
// FavoredCovered is false when no verified favored-glyph list exists for the
// zodiac; callers must not synthesize favored glyphs in that case.
type ZodiacRecord struct {
	Branch         string `json:"branch"`
	Zodiac         string `json:"zodiac"`
	TabooGlyphs    string `json:"taboo_glyphs"`
	FavoredGlyphs  string `json:"favored_glyphs"`
	FavoredCovered bool   `json:"favored_covered"`
	Source         string `json:"source"`
}

// ZodiacTable is a read-only index over the zodiac taboo asset.
type ZodiacTable struct {
	version  string
	byBranch map[string]ZodiacRecord
	byZodiac map[string]ZodiacRecord
}

// EmbeddedZodiac returns the read-only table embedded with the binary. It is
// the single source of truth for both the Web and v4.y evaluation paths.
func EmbeddedZodiac() (*ZodiacTable, Report, error) {
	data, err := zodiacFS.ReadFile("zodiac/zodiac-taboo.json")
	if err != nil {
		return nil, Report{}, err
	}
	man, err := zodiacFS.ReadFile("zodiac/MANIFEST.json")
	if err != nil {
		return nil, Report{}, err
	}
	return buildZodiacTable(data, man)
}

// OpenZodiac validates the zodiac asset against its manifest and builds an
// immutable lookup table. The asset is repository-owned data; no external
// resource is fetched at runtime.
func OpenZodiac(assetPath, manifestPath string) (*ZodiacTable, Report, error) {
	data, err := os.ReadFile(assetPath)
	if err != nil {
		return nil, Report{}, fmt.Errorf("read zodiac asset: %w", err)
	}
	man, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, Report{}, fmt.Errorf("read zodiac manifest: %w", err)
	}
	return buildZodiacTable(data, man)
}

func buildZodiacTable(data, man []byte) (*ZodiacTable, Report, error) {
	m, err := LoadManifestData(man)
	if err != nil {
		return nil, Report{}, err
	}
	rep, err := Validate(data, m)
	if err != nil {
		return nil, rep, err
	}
	if !rep.Passes {
		return nil, rep, fmt.Errorf("zodiac asset gate failed: %v", rep.Violations)
	}
	var records []ZodiacRecord
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, rep, fmt.Errorf("decode zodiac asset: %w", err)
	}
	t := &ZodiacTable{
		version:  m.AssetVersion,
		byBranch: make(map[string]ZodiacRecord, len(records)),
		byZodiac: make(map[string]ZodiacRecord, len(records)),
	}
	for _, r := range records {
		if r.Branch == "" || r.Zodiac == "" || r.TabooGlyphs == "" || r.Source == "" {
			return nil, rep, fmt.Errorf("incomplete zodiac record: %s/%s", r.Branch, r.Zodiac)
		}
		t.byBranch[r.Branch] = r
		t.byZodiac[r.Zodiac] = r
	}
	return t, rep, nil
}

func (t *ZodiacTable) Version() string { return t.version }

// LookupBranch returns the record for an earthly branch (子/丑/.../亥).
func (t *ZodiacTable) LookupBranch(branch string) (ZodiacRecord, bool) {
	if t == nil {
		return ZodiacRecord{}, false
	}
	r, ok := t.byBranch[branch]
	return r, ok
}

// LookupZodiac returns the record for a zodiac name (鼠/牛/.../猪).
func (t *ZodiacTable) LookupZodiac(zodiac string) (ZodiacRecord, bool) {
	if t == nil {
		return ZodiacRecord{}, false
	}
	r, ok := t.byZodiac[zodiac]
	return r, ok
}

// Hit reports whether one glyph is favored or taboo for the given branch, and
// whether a verified favored list exists for that branch.
func (t *ZodiacTable) Hit(branch, glyph string) (favored, taboo, covered bool) {
	r, ok := t.LookupBranch(branch)
	if !ok || glyph == "" {
		return false, false, false
	}
	runes := []rune(glyph)
	if len(runes) == 0 {
		return false, false, false
	}
	ch := runes[0]
	return strings.ContainsRune(r.FavoredGlyphs, ch),
		strings.ContainsRune(r.TabooGlyphs, ch),
		r.FavoredCovered
}
