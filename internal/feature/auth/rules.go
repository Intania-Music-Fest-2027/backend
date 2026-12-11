package auth

import (
	"strconv"
	"strings"
	"time"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const (
	studentDomain     = "student.chula.ac.th"
	staffDomain       = "chula.ac.th"
	engFaculty        = "21"
	academicYearStart = time.August
)

type Kind string

const (
	KindStudent  Kind = "student"
	KindStaff    Kind = "staff"
	KindExternal Kind = "external"
)

const (
	RoundEng      = "eng"
	RoundChula    = "chula"
	RoundExternal = "external"
)

type OpenRounds struct {
	Eng      bool
	Chula    bool
	External bool
}

type Identity struct {
	Email     string
	Kind      Kind
	StudentID string
	Faculty   string
	Year      int
}

func (id Identity) IsEng() bool {
	return id.Kind == KindStudent && id.Faculty == engFaculty
}

func Classify(email string, now time.Time) (Identity, error) {
	email = strings.ToLower(email)
	local, domain, _ := strings.Cut(email, "@")
	switch domain {
	case studentDomain:
		return classifyStudent(email, local, now)
	case staffDomain:
		return Identity{Email: email, Kind: KindStaff}, nil
	default:
		return Identity{Email: email, Kind: KindExternal}, nil
	}
}

func SignUpRound(id Identity, open OpenRounds) (string, bool) {
	current := currentRound(open)
	switch {
	case id.IsEng():
		if current == RoundExternal {
			return RoundChula, true
		}
		return current, current != ""
	case id.Kind == KindStudent:
		if current == RoundChula || current == RoundExternal {
			return RoundChula, true
		}
	default:
		if current == RoundExternal {
			return RoundExternal, true
		}
	}
	return "", false
}

func HostedDomainMatches(id Identity, hostedDomain string) bool {
	switch id.Kind {
	case KindStudent:
		return hostedDomain == studentDomain
	case KindStaff:
		return hostedDomain == staffDomain
	default:
		return true
	}
}

func classifyStudent(email, studentID string, now time.Time) (Identity, error) {
	invalid := apierr.New(apierr.CodeStudentIDInvalid, StudentIDInvalidDetail)
	if len(studentID) != 10 || strings.Trim(studentID, "0123456789") != "" {
		return Identity{}, invalid
	}
	entry, _ := strconv.Atoi(studentID[:2])
	year := academicYear(now)%100 - entry + 1
	if year < 1 {
		return Identity{}, invalid
	}
	return Identity{
		Email:     email,
		Kind:      KindStudent,
		StudentID: studentID,
		Faculty:   studentID[8:],
		Year:      year,
	}, nil
}

func academicYear(now time.Time) int {
	be := now.Year() + 543
	if now.Month() < academicYearStart {
		be--
	}
	return be
}

func currentRound(open OpenRounds) string {
	switch {
	case open.Chula && open.External:
		return RoundExternal
	case open.Chula:
		return RoundChula
	case open.Eng:
		return RoundEng
	default:
		return ""
	}
}
