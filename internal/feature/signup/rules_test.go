package signup_test

import (
	"errors"
	"testing"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/settings"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/signup"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

var (
	engStudent   = auth.Identity{Kind: auth.KindStudent, Faculty: "21"}
	chulaStudent = auth.Identity{Kind: auth.KindStudent, Faculty: "22"}
	chulaStaff   = auth.Identity{Kind: auth.KindStaff}
	external     = auth.Identity{Kind: auth.KindExternal}
)

func TestDecide_EveryUserTypeInEveryPhase(t *testing.T) {
	t.Parallel()
	group, note := "A", "Parent"
	phases := []settings.Phase{settings.PhaseClosed, settings.PhaseEng, settings.PhaseChula, settings.PhaseAll}
	tests := []struct {
		name     string
		id       auth.Identity
		form     signup.Form
		wantType string
		want     [4]string
	}{
		{"eng student", engStudent, signup.Form{EngGroup: &group}, "eng_student", [4]string{"", "eng", "chula", "chula"}},
		{"chula student", chulaStudent, signup.Form{}, "chula_student", [4]string{"", "", "chula", "chula"}},
		{"chula staff", chulaStaff, signup.Form{UserType: "chula_staff"}, "chula_staff", [4]string{"", "", "", "external"}},
		{"chula staff account picking alumni", chulaStaff, signup.Form{UserType: "chula_alumni"}, "chula_alumni", [4]string{"", "", "", "external"}},
		{"gmail picking chula staff", external, signup.Form{UserType: "chula_staff"}, "chula_staff", [4]string{"", "", "", "external"}},
		{"alumni", external, signup.Form{UserType: "chula_alumni"}, "chula_alumni", [4]string{"", "", "", "external"}},
		{"other", external, signup.Form{UserType: "other", UserTypeOther: &note}, "other", [4]string{"", "", "", "external"}},
	}
	for _, tt := range tests {
		for i, phase := range phases {
			t.Run(tt.name+" in phase "+string(phase), func(t *testing.T) {
				t.Parallel()
				got, err := signup.Decide(tt.id, phase, tt.form)
				if tt.want[i] == "" {
					assertCode(t, err, apierr.CodeRegistrationClosed)
					return
				}
				if err != nil {
					t.Fatalf("Decide error %v", err)
				}
				if got.UserType != tt.wantType || got.Round != tt.want[i] {
					t.Errorf("Decide = %+v, want %s in round %s", got, tt.wantType, tt.want[i])
				}
			})
		}
	}
}

func TestDecide_InvalidForm(t *testing.T) {
	t.Parallel()
	group, badGroup, note := "Dog", "U", "Parent"
	tests := []struct {
		name string
		id   auth.Identity
		form signup.Form
	}{
		{"eng student without a group", engStudent, signup.Form{}},
		{"eng student with an unknown group", engStudent, signup.Form{EngGroup: &badGroup}},
		{"chula student with a group", chulaStudent, signup.Form{EngGroup: &group}},
		{"external with a group", external, signup.Form{UserType: "chula_alumni", EngGroup: &group}},
		{"chula student picking a user type", chulaStudent, signup.Form{UserType: "other", UserTypeOther: &note}},
		{"chula staff account without a user type", chulaStaff, signup.Form{}},
		{"external without a user type", external, signup.Form{}},
		{"external picking a student type", external, signup.Form{UserType: "chula_student"}},
		{"other without a description", external, signup.Form{UserType: "other"}},
		{"alumni with a description", external, signup.Form{UserType: "chula_alumni", UserTypeOther: &note}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := signup.Decide(tt.id, settings.PhaseAll, tt.form)
			assertCode(t, err, apierr.CodeValidationFailed)
		})
	}
}

func TestSuggestedUserType(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		id          auth.Identity
		wantType    string
		wantCanPick bool
	}{
		{"eng student", engStudent, "eng_student", false},
		{"chula student", chulaStudent, "chula_student", false},
		{"chula staff account", chulaStaff, "chula_staff", true},
		{"external", external, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gotType, gotCanPick := signup.SuggestedUserType(tt.id)
			if gotType != tt.wantType || gotCanPick != tt.wantCanPick {
				t.Errorf("SuggestedUserType = %q, %v, want %q, %v", gotType, gotCanPick, tt.wantType, tt.wantCanPick)
			}
		})
	}
}

func assertCode(t *testing.T, err error, want apierr.Code) {
	t.Helper()
	var p *apierr.Problem
	if !errors.As(err, &p) || p.Code != want {
		t.Errorf("error %v, want %s", err, want)
	}
}
