package invite

import "strings"

const (
	codeLength   = 6
	codeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
	acceptBelow  = 256 / len(codeAlphabet) * len(codeAlphabet)
)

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
