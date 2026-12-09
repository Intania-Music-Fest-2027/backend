package invite

import (
	"strings"
	"testing"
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
