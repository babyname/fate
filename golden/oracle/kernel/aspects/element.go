package aspects

import (
	"fmt"
	"strings"

	"github.com/babyname/fate/v4/asset"
)

// Element scores the match between the two glyph elements and the profile's favored elements.
func Element(favored []string, c1, c2 asset.Entry) Result {
	hit := 0
	if contains(favored, c1.Element) {
		hit++
	}
	if contains(favored, c2.Element) {
		hit++
	}
	score := clamp(float64(hit) * 50)
	return Result{
		Name:  "element",
		Score: score,
		Reason: fmt.Sprintf("elements=%s,%s; favored=%s; matched=%d/2",
			c1.Element, c2.Element, strings.Join(favored, ","), hit),
	}
}

func contains(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}
