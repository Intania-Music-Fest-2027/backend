package settings

type Round string

const (
	RoundClosed Round = "closed"
	RoundEng    Round = "eng"
	RoundChula  Round = "chula"
	RoundAll    Round = "all"
)

type roundFlags struct {
	Eng, Chula, External bool
}

func (r Round) flags() (roundFlags, bool) {
	switch r {
	case RoundClosed:
		return roundFlags{}, true
	case RoundEng:
		return roundFlags{Eng: true}, true
	case RoundChula:
		return roundFlags{Eng: true, Chula: true}, true
	case RoundAll:
		return roundFlags{Eng: true, Chula: true, External: true}, true
	}
	return roundFlags{}, false
}

func roundOf(f roundFlags) Round {
	switch {
	case f.Chula && f.External:
		return RoundAll
	case f.Chula:
		return RoundChula
	case f.Eng:
		return RoundEng
	default:
		return RoundClosed
	}
}
