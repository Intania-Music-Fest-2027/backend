package invite

import (
	"regexp"
	"strings"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const (
	codeLength   = 6
	codeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
	acceptBelow  = 256 / len(codeAlphabet) * len(codeAlphabet)
)

var adminCodePattern = regexp.MustCompile(`^[A-Z0-9-]{4,32}$`)

type Rates struct {
	EngInviter   int32
	EngInvitee   int32
	OtherInviter int32
	OtherInvitee int32
}

func InvitePoints(inviterIsEng bool, r Rates) (inviter, invitee int32) {
	if inviterIsEng {
		return r.EngInviter, r.EngInvitee
	}
	return r.OtherInviter, r.OtherInvitee
}

func NormalizeCode(raw string) (string, bool) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if len(code) != codeLength {
		return "", false
	}
	for i := 0; i < len(code); i++ {
		c := code[i]
		if (c < '0' || c > '9') && (c < 'A' || c > 'Z') {
			return "", false
		}
	}
	return code, true
}

func ParseCode(raw string) (string, error) {
	code, ok := NormalizeCode(raw)
	if !ok {
		return "", apierr.New(apierr.CodeValidationFailed, "The invite code must be 6 letters or digits.")
	}
	return code, nil
}

func ValidateAdminCode(raw string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if !adminCodePattern.MatchString(code) {
		return "", apierr.New(apierr.CodeValidationFailed, "An admin code must be 4 to 32 letters, digits or dashes.")
	}
	if looksLikeInviteCode(code) {
		return "", apierr.New(apierr.CodeValidationFailed, "An admin code cannot look like an invite code.")
	}
	return code, nil
}

func looksLikeInviteCode(code string) bool {
	if len(code) != codeLength {
		return false
	}
	for i := 0; i < len(code); i++ {
		if strings.IndexByte(codeAlphabet, code[i]) < 0 {
			return false
		}
	}
	return true
}

func codeFromBytes(random []byte) (string, bool) {
	var b strings.Builder
	for _, r := range random {
		if int(r) >= acceptBelow {
			continue
		}
		b.WriteByte(codeAlphabet[int(r)%len(codeAlphabet)])
		if b.Len() == codeLength {
			return b.String(), true
		}
	}
	return "", false
}
