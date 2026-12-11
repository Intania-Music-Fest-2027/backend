package activities_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/activities"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

func TestParseTarget(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		qr        *string
		studentID *string
		want      activities.Target
		wantErr   bool
	}{
		{name: "qr only", qr: ptr("IMF27:abc"), want: activities.Target{QR: "IMF27:abc"}},
		{name: "student id only", studentID: ptr("6530000021"), want: activities.Target{StudentID: "6530000021"}},
		{name: "student id is trimmed", studentID: ptr(" 6530000021 "), want: activities.Target{StudentID: "6530000021"}},
		{name: "empty qr counts as missing", qr: ptr(""), studentID: ptr("6530000021"), want: activities.Target{StudentID: "6530000021"}},
		{name: "blank student id counts as missing", qr: ptr("IMF27:abc"), studentID: ptr("  "), want: activities.Target{QR: "IMF27:abc"}},
		{name: "both", qr: ptr("IMF27:abc"), studentID: ptr("6530000021"), wantErr: true},
		{name: "neither", wantErr: true},
		{name: "both empty", qr: ptr(""), studentID: ptr(""), wantErr: true},
		{name: "student id 9 digits", studentID: ptr("653000002"), wantErr: true},
		{name: "student id 11 digits", studentID: ptr("65300000211"), wantErr: true},
		{name: "student id with letters", studentID: ptr("65300000AB"), wantErr: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := activities.ParseTarget(c.qr, c.studentID)
			if c.wantErr {
				var p *apierr.Problem
				if !errors.As(err, &p) || p.Code != apierr.CodeValidationFailed {
					t.Fatalf("error = %v, want %s", err, apierr.CodeValidationFailed)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseTarget: %v", err)
			}
			if got != c.want {
				t.Errorf("target = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestSameScan(t *testing.T) {
	t.Parallel()
	act := uuid.New()
	cases := []struct {
		name          string
		storedAct     uuid.UUID
		storedStudent *string
		target        activities.Target
		want          bool
	}{
		{name: "same activity and student", storedAct: act, storedStudent: ptr("6500000121"), target: activities.Target{StudentID: "6500000121"}, want: true},
		{name: "other activity", storedAct: uuid.New(), storedStudent: ptr("6500000121"), target: activities.Target{StudentID: "6500000121"}, want: false},
		{name: "other student", storedAct: act, storedStudent: ptr("6500000221"), target: activities.Target{StudentID: "6500000121"}, want: false},
		{name: "stored person has no student id", storedAct: act, target: activities.Target{StudentID: "6500000121"}, want: false},
		{name: "qr cannot be compared before it is resolved", storedAct: act, storedStudent: ptr("6500000121"), target: activities.Target{QR: "IMF27:x"}, want: true},
		{name: "qr for other activity", storedAct: uuid.New(), target: activities.Target{QR: "IMF27:x"}, want: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := activities.SameScan(c.storedAct, c.storedStudent, act, c.target); got != c.want {
				t.Errorf("SameScan = %t, want %t", got, c.want)
			}
		})
	}
}

func ptr(s string) *string {
	return &s
}
