package measure

// VerdictTier is the single four-tier verdict enumeration. Semi-auspicious is
// a distinct tier and is never treated as equivalent to auspicious.
type VerdictTier int

const (
	Inauspicious VerdictTier = iota
	SemiAuspicious
	Auspicious
	GreatAuspicious
)

// Points is the single tier-to-score mapping. Exact enum switch only.
func (t VerdictTier) Points() float64 {
	switch t {
	case GreatAuspicious:
		return 20
	case Auspicious:
		return 15
	case SemiAuspicious:
		return 8
	case Inauspicious:
		return -5
	default:
		return -5
	}
}

func (t VerdictTier) Label() string {
	switch t {
	case GreatAuspicious:
		return "great_auspicious"
	case Auspicious:
		return "auspicious"
	case SemiAuspicious:
		return "semi_auspicious"
	case Inauspicious:
		return "inauspicious"
	default:
		return "inauspicious"
	}
}

// FromNumber maps a 1..81 number to a verdict tier by a pure deterministic rule.
// It is the single source of truth for verdict derivation.
func FromNumber(n int) VerdictTier {
	if n < 1 || n > 81 {
		return Inauspicious
	}
	mod := n % 9
	switch {
	case mod == 0 || mod == 1 || mod == 3:
		if n%2 == 1 {
			return GreatAuspicious
		}
		return Auspicious
	case mod == 2 || mod == 5 || mod == 7:
		return SemiAuspicious
	default:
		return Inauspicious
	}
}
