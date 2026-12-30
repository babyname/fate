package measure

import "testing"

func TestTiersAreDistinct(t *testing.T) {
	if SemiAuspicious.Points() == Auspicious.Points() {
		t.Fatal("semi-auspicious must not equal auspicious")
	}
	if Auspicious.Points() <= SemiAuspicious.Points() || SemiAuspicious.Points() <= Inauspicious.Points() {
		t.Fatal("tier ordering violated")
	}
	if GreatAuspicious.Points() <= Auspicious.Points() {
		t.Fatal("great-auspicious must exceed auspicious")
	}
	for n := 1; n <= 81; n++ {
		_ = FromNumber(n)
	}
	if FromNumber(0) != Inauspicious || FromNumber(82) != Inauspicious {
		t.Fatal("out-of-range number should be inauspicious")
	}
}
