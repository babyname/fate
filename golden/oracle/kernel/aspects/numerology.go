package aspects

import (
	"fmt"

	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/golden/oracle/kernel/measure"
)

func boundary(strokes int) int {
	n := strokes % 10
	if n == 0 {
		return 10
	}
	return n
}

// Numerology computes the five grid numbers from the single stroke scale and
// derives each verdict from the single tier rule.
func Numerology(scale measure.StrokeScale, surname asset.Strokes, c1, c2 asset.Entry) Result {
	s := scale.Of(surname)
	a := scale.Of(c1.Strokes)
	b := scale.Of(c2.Strokes)
	heaven := boundary(s + 1)
	person := boundary(s + a)
	earth := boundary(a + b)
	outer := boundary(s + b)
	total := boundary(s + a + b)

	grids := []int{heaven, person, earth, outer, total}
	sum := 0.0
	detail := ""
	for i, n := range grids {
		tier := measure.FromNumber(n)
		sum += tier.Points()
		if i > 0 {
			detail += ","
		}
		detail += fmt.Sprintf("%d:%s", n, tier.Label())
	}
	score := clamp(50 + sum/2)
	return Result{
		Name:   "numerology",
		Score:  score,
		Reason: fmt.Sprintf("scale=%s; grids=[%s]", scale.Label(), detail),
	}
}
