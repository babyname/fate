package asset

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEmbeddedZodiacMatchesFile(t *testing.T) {
	emb, rep, err := EmbeddedZodiac()
	if err != nil || !rep.Passes {
		t.Fatalf("embedded zodiac asset: rep=%+v err=%v", rep, err)
	}
	file, _, err := OpenZodiac(
		filepath.Join("zodiac", "zodiac-taboo.json"),
		filepath.Join("zodiac", "MANIFEST.json"),
	)
	if err != nil {
		t.Fatalf("file zodiac asset: %v", err)
	}
	if emb.Version() != file.Version() {
		t.Fatalf("version mismatch: embedded=%s file=%s", emb.Version(), file.Version())
	}
	for _, branch := range []string{"子", "丑", "寅", "卯", "辰", "巳", "午", "未", "申", "酉", "戌", "亥"} {
		a, ok1 := emb.LookupBranch(branch)
		b, ok2 := file.LookupBranch(branch)
		if !ok1 || !ok2 || a != b {
			t.Fatalf("record mismatch for %s: embedded=%+v file=%+v", branch, a, b)
		}
	}
}

func TestOpenZodiacAsset(t *testing.T) {
	table, rep, err := OpenZodiac(
		filepath.Join("zodiac", "zodiac-taboo.json"),
		filepath.Join("zodiac", "MANIFEST.json"),
	)
	if err != nil {
		t.Fatalf("open zodiac asset: %v", err)
	}
	if !rep.Passes || rep.RecordCount != 12 || table.Version() != "zodiac-taboo-1" {
		t.Fatalf("unexpected report: %+v version=%s", rep, table.Version())
	}
	rat, ok := table.LookupBranch("子")
	if !ok || rat.Zodiac != "鼠" || !rat.FavoredCovered {
		t.Fatalf("rat record missing favored coverage: %+v", rat)
	}
	// 鼠喜字表包含「安」，忌字表包含「炎」；属鼠忌火。
	if fav, taboo, covered := table.Hit("子", "安"); !fav || taboo || !covered {
		t.Fatalf("rat favored glyph 安: fav=%v taboo=%v covered=%v", fav, taboo, covered)
	}
	if fav, taboo, _ := table.Hit("子", "炎"); fav || !taboo {
		t.Fatalf("rat taboo glyph 炎: fav=%v taboo=%v", fav, taboo)
	}
	horse, ok := table.LookupZodiac("马")
	if !ok || horse.FavoredCovered || horse.FavoredGlyphs != "" {
		t.Fatalf("uncovered favored glyphs must not be synthesized: %+v", horse)
	}
	if _, _, covered := table.Hit("午", "安"); covered {
		t.Fatal("horse must report favored_covered=false")
	}
	if _, ok := table.LookupBranch("unknown"); ok {
		t.Fatal("unknown branch should not resolve")
	}
}

func TestOpenZodiacRejectsTamper(t *testing.T) {
	dir := t.TempDir()
	raw, err := os.ReadFile(filepath.Join("zodiac", "zodiac-taboo.json"))
	if err != nil {
		t.Fatal(err)
	}
	man, err := os.ReadFile(filepath.Join("zodiac", "MANIFEST.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "zodiac-taboo.json"), append(raw, ' '), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "MANIFEST.json"), man, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, rep, err := OpenZodiac(
		filepath.Join(dir, "zodiac-taboo.json"),
		filepath.Join(dir, "MANIFEST.json"),
	); err == nil || rep.Passes {
		t.Fatalf("tampered asset should fail manifest validation: rep=%+v err=%v", rep, err)
	}
}
