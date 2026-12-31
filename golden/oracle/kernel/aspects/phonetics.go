package aspects

import (
	"fmt"

	"github.com/babyname/fate/v4/asset"
)

func toneOf(reading string) int {
	for _, r := range reading {
		switch r {
		case 'ā', 'ē', 'ī', 'ō', 'ū', 'ǖ':
			return 1
		case 'á', 'é', 'í', 'ó', 'ú', 'ǘ':
			return 2
		case 'ǎ', 'ě', 'ǐ', 'ǒ', 'ǔ', 'ǚ':
			return 3
		case 'à', 'è', 'ì', 'ò', 'ù', 'ǜ':
			return 4
		}
	}
	return 0
}

// Phonetics scores tonal contrast between the two readings deterministically.
func Phonetics(c1, c2 asset.Entry) Result {
	r1, r2 := "", ""
	if len(c1.Readings) > 0 {
		r1 = c1.Readings[0]
	}
	if len(c2.Readings) > 0 {
		r2 = c2.Readings[0]
	}
	t1, t2 := toneOf(r1), toneOf(r2)
	score := 60.0
	if t1 > 0 && t2 > 0 && t1 != t2 {
		score = 100
	} else if t1 > 0 && t2 > 0 {
		score = 40
	}
	return Result{
		Name:   "phonetics",
		Score:  score,
		Reason: fmt.Sprintf("readings=%s,%s; tones=%d,%d", r1, r2, t1, t2),
	}
}
