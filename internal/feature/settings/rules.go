package settings

type Phase string

const (
	PhaseClosed Phase = "closed"
	PhaseEng    Phase = "eng"
	PhaseChula  Phase = "chula"
	PhaseAll    Phase = "all"
)

func PhaseOf(eng, chula, external bool) Phase {
	switch {
	case chula && external:
		return PhaseAll
	case chula:
		return PhaseChula
	case eng:
		return PhaseEng
	default:
		return PhaseClosed
	}
}

func Rounds(p Phase) (eng, chula, external bool) {
	switch p {
	case PhaseEng:
		return true, false, false
	case PhaseChula:
		return true, true, false
	case PhaseAll:
		return true, true, true
	default:
		return false, false, false
	}
}
