package apptest

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
)

const fakeGoogleAuthURL = "https://accounts.google.test/auth"

type FakeOIDC struct {
	mu               sync.Mutex
	requests         map[string]auth.AuthRequest
	codes            map[string]fakeGrant
	exchangeDeadline time.Time
}

type fakeGrant struct {
	request auth.AuthRequest
	claims  auth.Claims
}

func newFakeOIDC() *FakeOIDC {
	return &FakeOIDC{requests: map[string]auth.AuthRequest{}, codes: map[string]fakeGrant{}}
}

func (f *FakeOIDC) AuthCodeURL(a auth.AuthRequest) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests[a.State] = a
	q := url.Values{"state": {a.State}}
	if a.HostedDomain != "" {
		q.Set("hd", a.HostedDomain)
	}
	return fakeGoogleAuthURL + "?" + q.Encode()
}

func (f *FakeOIDC) Exchange(ctx context.Context, code string, a auth.AuthRequest) (auth.Claims, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.exchangeDeadline, _ = ctx.Deadline()
	grant, ok := f.codes[code]
	if !ok {
		return auth.Claims{}, errors.New("fake google: unknown code")
	}
	delete(f.codes, code)
	if grant.request.Verifier != a.Verifier || grant.request.Nonce != a.Nonce {
		return auth.Claims{}, errors.New("fake google: code was issued for another request")
	}
	return grant.claims, nil
}

func (f *FakeOIDC) ExchangeDeadline() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.exchangeDeadline
}

func (f *FakeOIDC) Grant(t testing.TB, state string, claims auth.Claims) string {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	req, ok := f.requests[state]
	if !ok {
		t.Fatalf("fake google: no login started with this state")
	}
	code := "code-" + state
	f.codes[code] = fakeGrant{request: req, claims: claims}
	return code
}

func (s *Server) StartGoogleLogin(t testing.TB, account string) (state string) {
	t.Helper()
	resp := s.Do(t, http.MethodGet, "/v1/auth/google/login?account="+account, nil)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("login: status %d", resp.StatusCode)
	}
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || !strings.HasPrefix(loc.String(), fakeGoogleAuthURL) {
		t.Fatalf("login: redirect to %q, want the fake Google", resp.Header.Get("Location"))
	}
	return loc.Query().Get("state")
}

func (s *Server) FinishGoogleLogin(t testing.TB, state string, claims auth.Claims) *Response {
	t.Helper()
	code := s.OIDC.Grant(t, state, claims)
	q := url.Values{"code": {code}, "state": {state}}
	return s.Do(t, http.MethodGet, "/v1/auth/callback/google?"+q.Encode(), nil)
}

func (s *Server) GoogleLogin(t testing.TB, claims auth.Claims) *Response {
	t.Helper()
	return s.FinishGoogleLogin(t, s.StartGoogleLogin(t, "other"), claims)
}

func (s *Server) LoginAs(t testing.TB, email string) {
	t.Helper()
	claims := auth.Claims{Email: email, EmailVerified: true}
	if _, domain, _ := strings.Cut(email, "@"); domain == "student.chula.ac.th" || domain == "chula.ac.th" {
		claims.HostedDomain = domain
	}
	resp := s.GoogleLogin(t, claims)
	if loc := resp.Header.Get("Location"); resp.StatusCode != http.StatusFound || loc != FrontendURL+"/" {
		t.Fatalf("login as user: status %d, redirect to %q. Seed the user first", resp.StatusCode, loc)
	}
}
