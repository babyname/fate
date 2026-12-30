package aspects

import (
	"fmt"

	"github.com/babyname/fate/v4/asset"
)

// branchElement maps a zodiac branch to its element by a pure rule.
func branchElement(branch string) string {
	switch branch {
	case "寅", "卯":
		return "木"
	case "巳", "午":
		return "火"
	case "辰", "戌", "丑", "未":
		return "土"
	case "申", "酉":
		return "金"
	case "亥", "子":
		return "水"
	default:
		return ""
	}
}

// Zodiac scores element compatibility and, when a versioned zodiac taboo table
// is supplied, glyph-level favored/taboo hits. It is pure and deterministic.
func Zodiac(branch string, c1, c2 asset.Entry, table *asset.ZodiacTable) Result {
	be := branchElement(branch)
	if be == "" {
		return Result{Name: "zodiac", Score: 50, Reason: "branch=unspecified"}
	}
	hit := 0
	if c1.Element == be {
		hit++
	}
	if c2.Element == be {
		hit++
	}
	score := 30.0 + float64(hit)*35
	reason := fmt.Sprintf("branch=%s; branch_element=%s; matched=%d/2", branch, be, hit)
	if table != nil {
		f1, t1, cov := table.Hit(branch, c1.Glyph)
		f2, t2, _ := table.Hit(branch, c2.Glyph)
		tabooHits := boolCount(t1, t2)
		favoredHits := boolCount(f1, f2)
		score += float64(favoredHits)*20 - float64(tabooHits)*25
		reason += fmt.Sprintf("; taboo=%d/2; favored=%d/2; favored_covered=%t; asset=%s",
			tabooHits, favoredHits, cov, table.Version())
	}
	return Result{
		Name:   "zodiac",
		Score:  clamp(score),
		Reason: reason,
	}
}

func boolCount(a, b bool) int {
	n := 0
	if a {
		n++
	}
	if b {
		n++
	}
	return n
}
