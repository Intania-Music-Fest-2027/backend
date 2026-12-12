package settings

import "testing"

func TestRoundFlags(t *testing.T) {
	tests := []struct {
		round Round
		want  roundFlags
	}{
		{RoundClosed, roundFlags{}},
		{RoundEng, roundFlags{Eng: true}},
		{RoundChula, roundFlags{Eng: true, Chula: true}},
		{RoundAll, roundFlags{Eng: true, Chula: true, External: true}},
	}
	for _, tt := range tests {
		t.Run(string(tt.round), func(t *testing.T) {
			got, ok := tt.round.flags()
			if !ok || got != tt.want {
				t.Errorf("flags() = %+v, %v; want %+v, true", got, ok, tt.want)
			}
			if back := roundOf(got); back != tt.round {
				t.Errorf("roundOf(flags()) = %q, want %q", back, tt.round)
			}
		})
	}
	if _, ok := Round("external").flags(); ok {
		t.Error(`Round("external").flags() ok, want unknown`)
	}
}

func TestRoundOf(t *testing.T) {
	tests := []struct {
		name  string
		flags roundFlags
		want  Round
	}{
		{"all off", roundFlags{}, RoundClosed},
		{"eng", roundFlags{Eng: true}, RoundEng},
		{"chula", roundFlags{Chula: true}, RoundChula},
		{"eng and chula", roundFlags{Eng: true, Chula: true}, RoundChula},
		{"chula and external", roundFlags{Chula: true, External: true}, RoundAll},
		{"all on", roundFlags{Eng: true, Chula: true, External: true}, RoundAll},
		{"external without chula", roundFlags{External: true}, RoundClosed},
		{"eng and external without chula", roundFlags{Eng: true, External: true}, RoundEng},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := roundOf(tt.flags); got != tt.want {
				t.Errorf("roundOf(%+v) = %q, want %q", tt.flags, got, tt.want)
			}
		})
	}
}
