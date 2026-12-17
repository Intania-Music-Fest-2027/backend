package settings_test

import (
	"testing"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/settings"
)

type rounds struct{ eng, chula, external bool }

func TestPhaseOf(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   rounds
		want settings.Phase
	}{
		{"nothing open", rounds{}, settings.PhaseClosed},
		{"eng only", rounds{eng: true}, settings.PhaseEng},
		{"eng and chula", rounds{eng: true, chula: true}, settings.PhaseChula},
		{"all three", rounds{eng: true, chula: true, external: true}, settings.PhaseAll},
		{"chula only", rounds{chula: true}, settings.PhaseChula},
		{"external only", rounds{external: true}, settings.PhaseClosed},
		{"eng and external", rounds{eng: true, external: true}, settings.PhaseEng},
		{"chula and external", rounds{chula: true, external: true}, settings.PhaseAll},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := settings.PhaseOf(tt.in.eng, tt.in.chula, tt.in.external); got != tt.want {
				t.Errorf("PhaseOf(%+v) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRounds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		phase settings.Phase
		want  rounds
	}{
		{settings.PhaseClosed, rounds{}},
		{settings.PhaseEng, rounds{eng: true}},
		{settings.PhaseChula, rounds{eng: true, chula: true}},
		{settings.PhaseAll, rounds{eng: true, chula: true, external: true}},
		{"unknown", rounds{}},
		{"", rounds{}},
	}
	for _, tt := range tests {
		t.Run(string(tt.phase), func(t *testing.T) {
			t.Parallel()
			eng, chula, external := settings.Rounds(tt.phase)
			if got := (rounds{eng, chula, external}); got != tt.want {
				t.Errorf("Rounds(%q) = %+v, want %+v", tt.phase, got, tt.want)
			}
		})
	}
}
