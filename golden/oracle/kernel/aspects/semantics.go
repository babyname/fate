package aspects

import (
	"fmt"
	"strings"

	"github.com/babyname/fate/v4/asset"
)

// Semantics scores admissibility, sense presence and cultural tier deterministically.
func Semantics(c1, c2 asset.Entry) Result {
	score := 20.0
	reasons := []string{}
	if c1.Admissible && c2.Admissible {
		score += 30
	} else {
		reasons = append(reasons, "inadmissible")
	}
	if strings.TrimSpace(c1.Sense) != "" && strings.TrimSpace(c2.Sense) != "" {
		score += 30
	} else {
		reasons = append(reasons, "missing_sense")
	}
	if c1.Tier == "common" && c2.Tier == "common" {
		score += 20
	}
	if len(reasons) == 0 {
		reasons = append(reasons, "admissible_with_sense")
	}
	return Result{
		Name:   "semantics",
		Score:  clamp(score),
		Reason: fmt.Sprintf("tiers=%s,%s; %s", c1.Tier, c2.Tier, strings.Join(reasons, ",")),
	}
}
