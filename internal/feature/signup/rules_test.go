package signup_test

import (
	"errors"
	"testing"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/signup"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

var (
	engStudent   = auth.Identity{Kind: auth.KindStudent, Faculty: "21"}
	chulaStudent = auth.Identity{Kind: auth.KindStudent, Faculty: "22"}
	chulaStaff   = auth.Identity{Kind: auth.KindStaff}
	external     = auth.Identity{Kind: auth.KindExternal}

	closed        = signup.OpenRounds{}
	engRound      = signup.OpenRounds{Eng: true}
	chulaRound    = signup.OpenRounds{Eng: true, Chula: true}
	externalRound = signup.OpenRounds{Eng: true, Chula: true, External: true}
)

func TestDecide_Rounds(t *testing.T) {
	t.Parallel()
	group := "A"
	note := "Parent"
	engForm := signup.Form{EngGroup: &group}
	tests := []struct {
		name     string
		id       auth.Identity
		open     signup.OpenRounds
		form     signup.Form
		wantType string
		want     string
	}{
		{"eng student in the eng round", engStudent, engRound, engForm, "eng_student", "eng"},
		{"eng student in the chula round", engStudent, chulaRound, engForm, "eng_student", "chula"},
		{"eng student in the external round is recorded as chula", engStudent, externalRound, engForm, "eng_student", "chula"},
		{"chula round without the eng switch", engStudent, signup.OpenRounds{Chula: true}, engForm, "eng_student", "chula"},
		{"chula student in the chula round", chulaStudent, chulaRound, signup.Form{}, "chula_student", "chula"},
		{"chula student in the external round is recorded as chula", chulaStudent, externalRound, signup.Form{}, "chula_student", "chula"},
		{"chula staff account in the external round", chulaStaff, externalRound, signup.Form{UserType: "chula_staff"}, "chula_staff", "external"},
		{"chula staff account picking alumni", chulaStaff, externalRound, signup.Form{UserType: "chula_alumni"}, "chula_alumni", "external"},
		{"gmail picking chula staff", external, externalRound, signup.Form{UserType: "chula_staff"}, "chula_staff", "external"},
		{"alumni in the external round", external, externalRound, signup.Form{UserType: "chula_alumni"}, "chula_alumni", "external"},
		{"other in the external round", external, externalRound, signup.Form{UserType: "other", UserTypeOther: &note}, "other", "external"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := signup.Decide(tt.id, tt.open, tt.form)
			if err != nil {
				t.Fatalf("Decide error %v", err)
			}
			if got.UserType != tt.wantType || got.Round != tt.want {
				t.Errorf("Decide = %+v, want %s in round %s", got, tt.wantType, tt.want)
			}
		})
	}
}

func TestDecide_Closed(t *testing.T) {
	t.Parallel()
	group := "A"
	tests := []struct {
		name string
		id   auth.Identity
		open signup.OpenRounds
		form signup.Form
	}{
		{"eng student while closed", engStudent, closed, signup.Form{EngGroup: &group}},
		{"chula student in the eng round", chulaStudent, engRound, signup.Form{}},
		{"chula staff in the eng round", chulaStaff, engRound, signup.Form{UserType: "chula_staff"}},
		{"chula staff in the chula round", chulaStaff, chulaRound, signup.Form{UserType: "chula_staff"}},
		{"external in the chula round", external, chulaRound, signup.Form{UserType: "chula_alumni"}},
		{"external switch alone does not open the external round", external, signup.OpenRounds{External: true}, signup.Form{UserType: "chula_alumni"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := signup.Decide(tt.id, tt.open, tt.form)
			assertCode(t, err, apierr.CodeRegistrationClosed)
		})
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
			_, err := signup.Decide(tt.id, externalRound, tt.form)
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
