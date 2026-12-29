package asset

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Manifest is the single contract for a versioned lexicon asset.
type Manifest struct {
	AssetVersion string             `json:"asset_version"`
	RecordCount  int                `json:"record_count"`
	SHA256       string             `json:"sha256"`
	FieldFloors  map[string]float64 `json:"field_floors"`
}

// FieldStat is the measured fill rate of one declared field.
type FieldStat struct {
	Field    string  `json:"field"`
	Filled   int     `json:"filled"`
	Total    int     `json:"total"`
	FillRate float64 `json:"fill_rate"`
	Floor    float64 `json:"floor"`
	Passes   bool    `json:"passes"`
}

// Report is the deterministic outcome of asset validation.
type Report struct {
	AssetVersion string      `json:"asset_version"`
	RecordCount  int         `json:"record_count"`
	SHA256       string      `json:"sha256"`
	Fields       []FieldStat `json:"fields"`
	Passes       bool        `json:"passes"`
	Violations   []string    `json:"violations,omitempty"`
}

// LoadManifest reads and decodes a manifest file. Unknown fields are rejected.
func LoadManifest(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("read manifest: %w", err)
	}
	return LoadManifestData(data)
}

// LoadManifestData decodes a manifest from memory. Unknown fields are rejected.
func LoadManifestData(data []byte) (Manifest, error) {
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("decode manifest: %w", err)
	}
	if m.AssetVersion == "" || m.SHA256 == "" || m.RecordCount <= 0 {
		return Manifest{}, fmt.Errorf("manifest requires asset_version, sha256 and positive record_count")
	}
	return m, nil
}

// Validate verifies checksum, record count and every declared field floor.
func Validate(data []byte, m Manifest) (Report, error) {
	sum := sha256.Sum256(data)
	actualSum := hex.EncodeToString(sum[:])
	rep := Report{
		AssetVersion: m.AssetVersion,
		SHA256:       actualSum,
		Passes:       true,
	}
	if !strings.EqualFold(actualSum, m.SHA256) {
		rep.Violations = append(rep.Violations, "sha256 mismatch")
		rep.Passes = false
	}

	var raw []map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return Report{}, fmt.Errorf("decode asset: %w", err)
	}
	rep.RecordCount = len(raw)
	if rep.RecordCount != m.RecordCount {
		rep.Violations = append(rep.Violations,
			fmt.Sprintf("record_count: got %d, want %d", rep.RecordCount, m.RecordCount))
		rep.Passes = false
	}

	fields := make([]string, 0, len(m.FieldFloors))
	for f := range m.FieldFloors {
		fields = append(fields, f)
	}
	sortStrings(fields)

	for _, field := range fields {
		floor := m.FieldFloors[field]
		filled := 0
		for _, rec := range raw {
			if isFilled(lookup(rec, field)) {
				filled++
			}
		}
		rate := 0.0
		if rep.RecordCount > 0 {
			rate = float64(filled) / float64(rep.RecordCount)
		}
		pass := rate >= floor
		rep.Fields = append(rep.Fields, FieldStat{
			Field:    field,
			Filled:   filled,
			Total:    rep.RecordCount,
			FillRate: rate,
			Floor:    floor,
			Passes:   pass,
		})
		if !pass {
			rep.Violations = append(rep.Violations,
				fmt.Sprintf("fill_rate %s: %.3f < %.3f", field, rate, floor))
			rep.Passes = false
		}
	}
	return rep, nil
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func lookup(rec map[string]any, dotted string) any {
	var cur any = rec
	for _, part := range strings.Split(dotted, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur, ok = m[part]
		if !ok {
			return nil
		}
	}
	return cur
}

func isFilled(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x > 0
	case string:
		return strings.TrimSpace(x) != ""
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	default:
		return true
	}
}
