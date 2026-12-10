package auth

import (
	"strings"
	"testing"
	"time"
)

func TestSigner(t *testing.T) {
	t.Parallel()
	s := signer{key: []byte("0123456789abcdef0123456789abcdef")}
	now := time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)
	token := s.sign(purposeSession, "user-1", now.Add(time.Hour))

	tests := []struct {
		name    string
		signer  signer
		purpose purpose
		token   string
		now     time.Time
		ok      bool
	}{
		{"valid", s, purposeSession, token, now, true},
		{"one second before expiry", s, purposeSession, token, now.Add(time.Hour - time.Second), true},
		{"at expiry", s, purposeSession, token, now.Add(time.Hour), false},
		{"other purpose", s, purposePending, token, now, false},
		{"other key", signer{key: []byte("another key, also 32 bytes long!")}, purposeSession, token, now, false},
		{"payload swapped", s, purposeSession, b64.EncodeToString([]byte("user-2")) + token[strings.Index(token, "."):], now, false},
		{"expiry pushed back", s, purposeSession, strings.Replace(token, ".1", ".2", 1), now, false},
		{"empty", s, purposeSession, "", now, false},
		{"garbage", s, purposeSession, "a.b.c", now, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			payload, ok := tt.signer.verify(tt.purpose, tt.token, tt.now)
			if ok != tt.ok {
				t.Fatalf("verify ok = %v, want %v", ok, tt.ok)
			}
			if ok && payload != "user-1" {
				t.Errorf("payload %q, want user-1", payload)
			}
		})
	}
}
