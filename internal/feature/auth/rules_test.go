package auth_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

func TestClassify(t *testing.T) {
	t.Parallel()
	dec2026 := date(2026, time.December, 9)
	tests := []struct {
		name  string
		email string
		now   time.Time
		want  auth.Identity
	}{
		{
			name:  "first-year engineering student",
			email: "6930012321@student.chula.ac.th",
			now:   dec2026,
			want:  auth.Identity{Email: "6930012321@student.chula.ac.th", Kind: auth.KindStudent, StudentID: "6930012321", Faculty: "21", Year: 1},
		},
		{
			name:  "fifth-year student of another faculty",
			email: "6530012322@student.chula.ac.th",
			now:   dec2026,
			want:  auth.Identity{Email: "6530012322@student.chula.ac.th", Kind: auth.KindStudent, StudentID: "6530012322", Faculty: "22", Year: 5},
		},
		{
			name:  "upper-case email is lower-cased",
			email: "6930012321@STUDENT.Chula.ac.th",
			now:   dec2026,
			want:  auth.Identity{Email: "6930012321@student.chula.ac.th", Kind: auth.KindStudent, StudentID: "6930012321", Faculty: "21", Year: 1},
		},
		{
			name:  "last day before the academic year turns",
			email: "6930012321@student.chula.ac.th",
			now:   date(2027, time.July, 31),
			want:  auth.Identity{Email: "6930012321@student.chula.ac.th", Kind: auth.KindStudent, StudentID: "6930012321", Faculty: "21", Year: 1},
		},
		{
			name:  "first day of the next academic year",
			email: "6930012321@student.chula.ac.th",
			now:   date(2027, time.August, 1),
			want:  auth.Identity{Email: "6930012321@student.chula.ac.th", Kind: auth.KindStudent, StudentID: "6930012321", Faculty: "21", Year: 2},
		},
		{
			name:  "chula staff",
			email: "Somchai.S@chula.ac.th",
			now:   dec2026,
			want:  auth.Identity{Email: "somchai.s@chula.ac.th", Kind: auth.KindStaff},
		},
		{
			name:  "gmail",
			email: "someone@gmail.com",
			now:   dec2026,
			want:  auth.Identity{Email: "someone@gmail.com", Kind: auth.KindExternal},
		},
		{
			name:  "look-alike domain is external",
			email: "6930012321@student.chula.ac.th.example.com",
			now:   dec2026,
			want:  auth.Identity{Email: "6930012321@student.chula.ac.th.example.com", Kind: auth.KindExternal},
		},
		{
			name:  "subdomain of chula is external",
			email: "someone@eng.chula.ac.th",
			now:   dec2026,
			want:  auth.Identity{Email: "someone@eng.chula.ac.th", Kind: auth.KindExternal},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := auth.Classify(tt.email, tt.now)
			if err != nil {
				t.Fatalf("Classify(%q) error %v", tt.email, err)
			}
			if got != tt.want {
				t.Errorf("Classify(%q) = %+v, want %+v", tt.email, got, tt.want)
			}
		})
	}
}

func TestClassify_InvalidStudentID(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		local string
	}{
		{"nine digits", "693001232"},
		{"eleven digits", "69300123210"},
		{"letters", "69300123ab"},
		{"name instead of id", "somchai.s"},
		{"entry year after the current academic year", "7030012321"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := auth.Classify(tt.local+"@student.chula.ac.th", date(2026, time.December, 9))
			var p *apierr.Problem
			if !errors.As(err, &p) || p.Code != apierr.CodeStudentIDInvalid {
				t.Errorf("Classify(%q) error %v, want %s", tt.local, err, apierr.CodeStudentIDInvalid)
			}
		})
	}
}

func TestIdentity_IsEng(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		id   auth.Identity
		want bool
	}{
		{"engineering student", auth.Identity{Kind: auth.KindStudent, Faculty: "21"}, true},
		{"other faculty", auth.Identity{Kind: auth.KindStudent, Faculty: "22"}, false},
		{"staff", auth.Identity{Kind: auth.KindStaff}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.id.IsEng(); got != tt.want {
				t.Errorf("IsEng() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestHostedDomainMatches(t *testing.T) {
	t.Parallel()
	student := auth.Identity{Kind: auth.KindStudent}
	staff := auth.Identity{Kind: auth.KindStaff}
	external := auth.Identity{Kind: auth.KindExternal}
	tests := []struct {
		name string
		id   auth.Identity
		hd   string
		want bool
	}{
		{"student from the student workspace", student, "student.chula.ac.th", true},
		{"student without a workspace", student, "", false},
		{"student from the staff workspace", student, "chula.ac.th", false},
		{"staff from the staff workspace", staff, "chula.ac.th", true},
		{"staff without a workspace", staff, "", false},
		{"staff from the student workspace", staff, "student.chula.ac.th", false},
		{"gmail", external, "", true},
		{"other workspace", external, "example.com", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := auth.HostedDomainMatches(tt.id, tt.hd); got != tt.want {
				t.Errorf("HostedDomainMatches(%s, %q) = %v, want %v", tt.id.Kind, tt.hd, got, tt.want)
			}
		})
	}
}

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 12, 0, 0, 0, time.UTC)
}
