package signup

import (
	"slices"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/rank"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const (
	typeEngStudent   = "eng_student"
	typeChulaStudent = "chula_student"
	typeChulaStaff   = "chula_staff"
	typeChulaAlumni  = "chula_alumni"
	typeOther        = "other"

	registrationClosedDetail = "Registration is not open for your account yet."

	roundEng      = "eng"
	roundChula    = "chula"
	roundExternal = "external"
)

type OpenRounds struct {
	Eng      bool
	Chula    bool
	External bool
}

type Form struct {
	UserType      string
	UserTypeOther *string
	EngGroup      *string
}

type Decision struct {
	UserType string
	Round    string
}

func Decide(id auth.Identity, open OpenRounds, f Form) (Decision, error) {
	userType, err := userTypeOf(id, f)
	if err != nil {
		return Decision{}, err
	}
	if (f.UserTypeOther != nil) != (userType == typeOther) {
		return Decision{}, invalid("Send userTypeOther only when userType is other.")
	}
	if userType == typeEngStudent {
		if f.EngGroup == nil || !slices.Contains(rank.EngGroups, *f.EngGroup) {
			return Decision{}, invalid("Choose an Engineering group: A, B, C, Dog, E, F, G, H, J, K, L, M, N, P, Q, R, S or T.")
		}
	} else if f.EngGroup != nil {
		return Decision{}, invalid("Only Engineering students have an Engineering group.")
	}

	round, ok := roundFor(userType, currentRound(open))
	if !ok {
		return Decision{}, apierr.New(apierr.CodeRegistrationClosed, registrationClosedDetail)
	}
	return Decision{UserType: userType, Round: round}, nil
}

func SuggestedUserType(id auth.Identity) (userType string, canPick bool) {
	switch {
	case id.IsEng():
		return typeEngStudent, false
	case id.Kind == auth.KindStudent:
		return typeChulaStudent, false
	case id.Kind == auth.KindStaff:
		return typeChulaStaff, true
	default:
		return "", true
	}
}

func userTypeOf(id auth.Identity, f Form) (string, error) {
	if id.Kind == auth.KindStudent {
		if f.UserType != "" {
			return "", invalid("Send userType only when signing in without a Chula student account.")
		}
		if id.IsEng() {
			return typeEngStudent, nil
		}
		return typeChulaStudent, nil
	}
	if f.UserType != typeChulaStaff && f.UserType != typeChulaAlumni && f.UserType != typeOther {
		return "", invalid("Choose chula_staff, chula_alumni or other as userType.")
	}
	return f.UserType, nil
}

func currentRound(open OpenRounds) string {
	switch {
	case open.Chula && open.External:
		return roundExternal
	case open.Chula:
		return roundChula
	case open.Eng:
		return roundEng
	default:
		return ""
	}
}

func roundFor(userType, current string) (string, bool) {
	switch userType {
	case typeEngStudent:
		if current == roundExternal {
			return roundChula, true
		}
		return current, current != ""
	case typeChulaStudent:
		if current == roundChula || current == roundExternal {
			return roundChula, true
		}
	default:
		if current == roundExternal {
			return roundExternal, true
		}
	}
	return "", false
}

func invalid(detail string) error {
	return apierr.New(apierr.CodeValidationFailed, detail)
}
