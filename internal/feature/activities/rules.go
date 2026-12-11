package activities

import (
	"regexp"
	"strings"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const (
	oneTargetDetail = "Send exactly one of qr or studentId."
	studentIDDetail = "The student ID must be 10 digits."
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

func trimmed(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}
