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

// Zodiac scores element compatibility with the zodiac branch deterministically.
func Zodiac(branch string, c1, c2 asset.Entry) Result {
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
	return Result{
		Name:   "zodiac",
		Score:  clamp(score),
		Reason: fmt.Sprintf("branch=%s; branch_element=%s; matched=%d/2", branch, be, hit),
	}
}
