package invite

import (
	"errors"
	"strings"
	"testing"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

func TestNormalizeCode(t *testing.T) {
	t.Parallel()
	cases := []struct {
		raw  string
		want string
		ok   bool
	}{
		{"AB12CD", "AB12CD", true},
		{" ab12cd ", "AB12CD", true},
		{"\tZz9yY8\n", "ZZ9YY8", true},
		{"00000A", "00000A", true},
		{"AB12C", "", false},
		{"AB12CDE", "", false},
		{"", "", false},
		{"AB-2CD", "", false},
		{"AB 2CD", "", false},
		{"ÄB12CD", "", false},
		{"กขคงจฉ", "", false},
	}
	for _, c := range cases {
		got, ok := NormalizeCode(c.raw)
		if got != c.want || ok != c.ok {
			t.Errorf("NormalizeCode(%q) = %q, %v; want %q, %v", c.raw, got, ok, c.want, c.ok)
		}
	}
}

func TestParseCode(t *testing.T) {
	t.Parallel()
	cases := []struct {
		raw  string
		want string
		ok   bool
	}{
		{" ab12cd ", "AB12CD", true},
		{"ZZ9YY8", "ZZ9YY8", true},
		{"AB", "", false},
		{"", "", false},
		{"AB-2CD", "", false},
	}
	for _, c := range cases {
		got, err := ParseCode(c.raw)
		if c.ok {
			if err != nil || got != c.want {
				t.Errorf("ParseCode(%q) = %q, %v; want %q", c.raw, got, err, c.want)
			}
			continue
		}
		var p *apierr.Problem
		if !errors.As(err, &p) || p.Code != apierr.CodeValidationFailed || got != "" {
			t.Errorf("ParseCode(%q) = %q, %v; want VALIDATION_FAILED", c.raw, got, err)
		}
	}
}

func TestInvitePoints(t *testing.T) {
	t.Parallel()
	rates := Rates{EngInviter: 5, EngInvitee: 3, OtherInviter: 2, OtherInvitee: 1}
	cases := []struct {
		name                     string
		eng                      bool
		wantInviter, wantInvitee int32
	}{
		{"eng inviter gets the eng rates", true, 5, 3},
		{"other inviter gets the other rates", false, 2, 1},
	}
	for _, c := range cases {
		inviter, invitee := InvitePoints(c.eng, rates)
		if inviter != c.wantInviter || invitee != c.wantInvitee {
			t.Errorf("%s: got %d/%d, want %d/%d", c.name, inviter, invitee, c.wantInviter, c.wantInvitee)
		}
	}
}

func TestValidateAdminCode(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		raw  string
		want string
		ok   bool
	}{
		{"trims and upper-cases", " imf888 ", "IMF888", true},
		{"dash allowed", "eng-vip", "ENG-VIP", true},
		{"shortest", "abcd", "ABCD", true},
		{"longest", strings.Repeat("A", 32), strings.Repeat("A", 32), true},
		{"6 chars with a look-alike is not an invite code", "AB12CD", "AB12CD", true},
		{"6 chars with a dash is not an invite code", "ABCDE-", "ABCDE-", true},
		{"7 invite-alphabet chars is not an invite code", "ABCDEFG", "ABCDEFG", true},
		{"too short", "ABC", "", false},
		{"too long", strings.Repeat("A", 33), "", false},
		{"empty", "  ", "", false},
		{"space inside", "IMF 888", "", false},
		{"underscore", "IMF_888", "", false},
		{"thai", "ไทยไทย", "", false},
		{"looks like an invite code", "abcdef", "", false},
		{"looks like an invite code with digits", "XYZ234", "", false},
	}
	for _, c := range cases {
		got, err := ValidateAdminCode(c.raw)
		if c.ok {
			if err != nil || got != c.want {
				t.Errorf("%s: ValidateAdminCode(%q) = %q, %v; want %q", c.name, c.raw, got, err, c.want)
			}
			continue
		}
		var p *apierr.Problem
		if !errors.As(err, &p) || p.Code != apierr.CodeValidationFailed || got != "" {
			t.Errorf("%s: ValidateAdminCode(%q) = %q, %v; want VALIDATION_FAILED", c.name, c.raw, got, err)
		}
	}
}

func TestNewCode_ValidAndSpread(t *testing.T) {
	t.Parallel()
	const n = 10000
	seen := make(map[string]struct{}, n)
	for range n {
		code, err := newCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(code) != codeLength {
			t.Fatalf("code %q has length %d", code, len(code))
		}
		for _, c := range code {
			if !strings.ContainsRune(codeAlphabet, c) {
				t.Fatalf("code %q has %q, which is not in the alphabet", code, c)
			}
		}
		if _, ok := NormalizeCode(code); !ok {
			t.Fatalf("generated code %q does not pass NormalizeCode", code)
		}
		seen[code] = struct{}{}
	}
	if len(seen) < n-10 {
		t.Errorf("only %d unique codes out of %d", len(seen), n)
	}
}

func TestCodeFromBytes_SkipsBiasedBytes(t *testing.T) {
	t.Parallel()
	got, ok := codeFromBytes([]byte{255, 248, 0, 1, 2, 3, 4, 30})
	if !ok || got != "23456Z" {
		t.Errorf("codeFromBytes = %q, %v; want %q, true", got, ok, "23456Z")
	}
	if _, ok := codeFromBytes([]byte{255, 0, 1}); ok {
		t.Error("codeFromBytes should fail when there are not enough usable bytes")
	}
}
