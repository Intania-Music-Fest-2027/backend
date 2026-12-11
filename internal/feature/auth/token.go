package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

type purpose string

const (
	purposeSession purpose = "session"
	purposePending purpose = "pending"
	purposeOAuth   purpose = "oauth"
)

var b64 = base64.RawURLEncoding

type signer struct {
	key []byte
}

func (s signer) sign(p purpose, payload string, expires time.Time) string {
	body := b64.EncodeToString([]byte(payload)) + "." + strconv.FormatInt(expires.Unix(), 10)
	return body + "." + b64.EncodeToString(s.mac(p, body))
}

func (s signer) verify(p purpose, token string, now time.Time) (string, bool) {
	body, sig, ok := cutLast(token, ".")
	if !ok {
		return "", false
	}
	got, err := b64.DecodeString(sig)
	if err != nil || !hmac.Equal(got, s.mac(p, body)) {
		return "", false
	}
	encoded, exp, ok := cutLast(body, ".")
	if !ok {
		return "", false
	}
	unix, err := strconv.ParseInt(exp, 10, 64)
	if err != nil || !now.Before(time.Unix(unix, 0)) {
		return "", false
	}
	payload, err := b64.DecodeString(encoded)
	if err != nil {
		return "", false
	}
	return string(payload), true
}

func (s signer) mac(p purpose, body string) []byte {
	h := hmac.New(sha256.New, s.key)
	h.Write([]byte(p))
	h.Write([]byte{0})
	h.Write([]byte(body))
	return h.Sum(nil)
}

func cutLast(s, sep string) (before, after string, ok bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return "", "", false
	}
	return s[:i], s[i+len(sep):], true
}
