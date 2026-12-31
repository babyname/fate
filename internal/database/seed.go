package database

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"runtime"
	"sync"

	"github.com/babyname/fate/v4/ent"
	"github.com/babyname/fate/v4/resources"
)

// seedChar matches the JSON schema of resources/character.json.
type seedChar struct {
	Char              string   `json:"char"`
	Unicode           string   `json:"unicode,omitempty"`
	IsSimplified      bool     `json:"is_simplified"`
	IsTraditional     bool     `json:"is_traditional"`
	IsKangxi          bool     `json:"is_kangxi"`
	IsVariant         bool     `json:"is_variant"`
	IsAncient         bool     `json:"is_ancient"`
	Pinyin            []string `json:"pinyin,omitempty"`
	Radical           string   `json:"radical,omitempty"`
	RadicalStroke     int      `json:"radical_stroke,omitempty"`
	SimplifiedStroke  int      `json:"simplified_stroke,omitempty"`
	TraditionalStroke int      `json:"traditional_stroke,omitempty"`
	KangxiStroke      int      `json:"kangxi_stroke,omitempty"`
	ScienceStroke     int      `json:"science_stroke,omitempty"`
	WuXing            string   `json:"wu_xing,omitempty"`
	Regular           bool     `json:"regular"`
	CommonLevel       int      `json:"common_level,omitempty"`
	GenderHint        string   `json:"gender_hint,omitempty"`
	Nameable          bool     `json:"nameable"`
	Meaning           string   `json:"meaning,omitempty"`
	Source            string   `json:"source,omitempty"`
	SourceConfidence  float64  `json:"source_confidence,omitempty"`
	Comment           string   `json:"comment,omitempty"`
	SimplifiedOfChar  string   `json:"simplified_of_char,omitempty"`
	VariantOfChar     string   `json:"variant_of_char,omitempty"`
}

var seedMu sync.Mutex

// EnsureSeeded populates an empty local database from the embedded character
// resource so that a freshly downloaded binary works without extra setup.
// It returns the number of inserted characters (0 when already seeded).
func EnsureSeeded(ctx context.Context, client *ent.Client) (int, error) {
	seedMu.Lock()
	defer seedMu.Unlock()

	count, err := client.Character.Query().Count(ctx)
	if err != nil {
		return 0, fmt.Errorf("count characters: %w", err)
	}
	if count > 0 {
		return 0, nil
	}

	var seeds []seedChar
	if err := json.Unmarshal(resources.CharacterJSON, &seeds); err != nil {
		return 0, fmt.Errorf("parse embedded character resource: %w", err)
	}

	charMap := make(map[string]*ent.Character, len(seeds))
	imported := 0
	for _, s := range seeds {
		builder := client.Character.Create().
			SetChar(s.Char).
			SetIsSimplified(s.IsSimplified).
			SetIsTraditional(s.IsTraditional).
			SetIsKangxi(s.IsKangxi).
			SetIsVariant(s.IsVariant).
			SetIsAncient(s.IsAncient).
			SetRegular(s.Regular).
			SetNameable(s.Nameable)
		if s.Unicode != "" {
			builder.SetUnicode(s.Unicode)
		}
		if len(s.Pinyin) > 0 {
			builder.SetPinyin(s.Pinyin)
		}
		if s.Radical != "" {
			builder.SetRadical(s.Radical)
		}
		if s.RadicalStroke > 0 {
			builder.SetRadicalStroke(s.RadicalStroke)
		}
		if s.SimplifiedStroke > 0 {
			builder.SetSimplifiedStroke(s.SimplifiedStroke)
		}
		if s.TraditionalStroke > 0 {
			builder.SetTraditionalStroke(s.TraditionalStroke)
		}
		if s.KangxiStroke > 0 {
			builder.SetKangxiStroke(s.KangxiStroke)
		}
		if s.ScienceStroke > 0 {
			builder.SetScienceStroke(s.ScienceStroke)
		}
		if s.WuXing != "" {
			builder.SetWuXing(s.WuXing)
		}
		if s.CommonLevel > 0 {
			builder.SetCommonLevel(s.CommonLevel)
		}
		if s.GenderHint != "" {
			builder.SetGenderHint(s.GenderHint)
		}
		if s.Meaning != "" {
			builder.SetMeaning(s.Meaning)
		}
		if s.Source != "" {
			builder.SetSource(s.Source)
		}
		if s.SourceConfidence > 0 {
			builder.SetSourceConfidence(s.SourceConfidence)
		}
		if s.Comment != "" {
			builder.SetComment(s.Comment)
		}
		created, err := builder.Save(ctx)
		if err != nil {
			return imported, fmt.Errorf("import character %q: %w", s.Char, err)
		}
		charMap[s.Char] = created
		imported++
	}

	for _, s := range seeds {
		thisChar, ok := charMap[s.Char]
		if !ok {
			continue
		}
		updater := thisChar.Update()
		updated := false
		if s.SimplifiedOfChar != "" {
			if target, ok := charMap[s.SimplifiedOfChar]; ok {
				updater.AddSimplifiedOf(target)
				updated = true
			}
		}
		if s.VariantOfChar != "" {
			if target, ok := charMap[s.VariantOfChar]; ok {
				updater.SetVariantOf(target)
				updated = true
			}
		}
		if updated {
			// Simplified/variant links may conflict on duplicate mappings; they
			// are auxiliary relations and must not block first-run setup.
			_ = updater.Exec(ctx)
		}
	}
	return imported, nil
}

// OpenBrowser launches the default browser for url on the current platform.
// Errors are ignored because headless environments may have no browser.
func OpenBrowser(url string) error {
	var cmd string
	var args []string
	switch runtime.GOOS {
	case "windows":
		cmd = "rundll32"
		args = []string{"url.dll,FileProtocolHandler", url}
	case "darwin":
		cmd = "open"
		args = []string{url}
	default:
		cmd = "xdg-open"
		args = []string{url}
	}
	return exec.Command(cmd, args...).Start()
}
