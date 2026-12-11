package activities

import (
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const (
	oneTargetDetail = "Send exactly one of qr or studentId."
	studentIDDetail = "The student ID must be 10 digits."
	nilKeyDetail    = "The idempotency key must not be the nil UUID."
)

var studentIDPattern = regexp.MustCompile(`^[0-9]{10}$`)

type Target struct {
	QR        string
	StudentID string
}

func ParseTarget(qr, studentID *string) (Target, error) {
	q := trimmed(qr)
	sid := trimmed(studentID)
	if (q == "") == (sid == "") {
		return Target{}, apierr.New(apierr.CodeValidationFailed, oneTargetDetail)
	}
	if q != "" {
		return Target{QR: q}, nil
	}
	if !studentIDPattern.MatchString(sid) {
		return Target{}, apierr.New(apierr.CodeValidationFailed, studentIDDetail)
	}
	return Target{StudentID: sid}, nil
}

func CheckKey(key uuid.UUID) error {
	if key == uuid.Nil {
		return apierr.New(apierr.CodeValidationFailed, nilKeyDetail)
	}
	return nil
}

func SameScan(storedActivity uuid.UUID, storedStudentID *string, activity uuid.UUID, target Target) bool {
	if storedActivity != activity {
		return false
	}
	if target.StudentID == "" {
		return true
	}
	return storedStudentID != nil && strings.TrimSpace(*storedStudentID) == target.StudentID
}

func trimmed(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}
