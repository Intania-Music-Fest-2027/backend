package app_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/config"
)

const (
	prodOrigin    = "https://intaniamusicfest.intania.org"
	devOrigin     = "http://localhost:3000"
	stagingOrigin = "https://preview.intaniamusicfest.intania.org"
	vercelOrigin  = "https://imf-frontend-opal.vercel.app"
	evilOrigin    = "https://intaniamusicfest.intania.org.evil.com"
	httpsRedirect = "https://api-staging.intaniamusicfest.intania.org/v1/auth/callback/google"
)

func TestOriginCheck_WriteWithDisallowedOriginIsRejected(t *testing.T) {
	t.Parallel()
	for _, origin := range []string{evilOrigin, "null", "http://intaniamusicfest.intania.org", "https://evil.vercel.app"} {
		t.Run(origin, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signInAdmin(t, s)

			resp := s.DoWithHeader(t, http.MethodPatch, "/v1/admin/settings", map[string]any{"rewardPageOpen": true}, originHeader(origin))
			if resp.StatusCode != http.StatusForbidden || resp.Code(t) != "FORBIDDEN" {
				t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
			}
			if rewardPageOpen(t, s) {
				t.Error("the rejected write changed the setting")
			}
		})
	}
}

func TestOriginCheck_WriteWithAllowedOriginOrNoOriginWorks(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		origin string
	}{
		{"no origin", ""},
		{"prod frontend", prodOrigin},
		{"localhost in dev", devOrigin},
		{"subdomain in dev", stagingOrigin},
		{"vercel staging frontend in dev", vercelOrigin},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signInAdmin(t, s)

			resp := s.DoWithHeader(t, http.MethodPatch, "/v1/admin/settings", map[string]any{"rewardPageOpen": true}, originHeader(tc.origin))
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
			}
			if !rewardPageOpen(t, s) {
				t.Error("the write did not change the setting")
			}
		})
	}
}

func TestOriginCheck_ProdRejectsDevOrigins(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t, apptest.WithEnv(config.EnvProd))
	for _, origin := range []string{devOrigin, stagingOrigin, vercelOrigin} {
		resp := s.DoWithHeader(t, http.MethodPost, "/v1/auth/logout", nil, originHeader(origin))
		if resp.StatusCode != http.StatusForbidden || resp.Code(t) != "FORBIDDEN" {
			t.Errorf("origin %s: status %d, body %s", origin, resp.StatusCode, resp.Body)
		}
	}
	resp := s.DoWithHeader(t, http.MethodPost, "/v1/auth/logout", nil, originHeader(prodOrigin))
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("prod origin: status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestOriginCheck_WriteWithTwoOriginHeadersIsRejected(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signInAdmin(t, s)
	for _, origins := range [][]string{{prodOrigin, evilOrigin}, {prodOrigin, devOrigin}} {
		resp := s.DoWithHeader(t, http.MethodPatch, "/v1/admin/settings", map[string]any{"rewardPageOpen": true}, http.Header{"Origin": origins})
		if resp.StatusCode != http.StatusForbidden || resp.Code(t) != "FORBIDDEN" {
			t.Errorf("origins %v: status %d, body %s", origins, resp.StatusCode, resp.Body)
		}
	}
	if rewardPageOpen(t, s) {
		t.Error("a rejected write changed the setting")
	}
}

func TestOriginCheck_ReadsAreNotChecked(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	resp := s.DoWithHeader(t, http.MethodGet, "/healthz", nil, originHeader(evilOrigin))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestCORS_PreflightFromAllowedOrigin(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	for _, origin := range []string{prodOrigin, devOrigin, stagingOrigin, vercelOrigin} {
		resp := preflight(t, s, origin)
		if got := resp.Header.Get("Access-Control-Allow-Origin"); got != origin {
			t.Errorf("origin %s: Allow-Origin %q", origin, got)
		}
		if got := resp.Header.Get("Access-Control-Allow-Credentials"); got != "true" {
			t.Errorf("origin %s: Allow-Credentials %q", origin, got)
		}
	}
}

func TestCORS_PreflightFromDisallowedOrigin(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	for _, origin := range []string{evilOrigin, "null"} {
		resp := preflight(t, s, origin)
		if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("origin %s: Allow-Origin %q, want none", origin, got)
		}
	}
}

func TestCORS_ProdAllowsOnlyTheProdFrontend(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t, apptest.WithEnv(config.EnvProd))
	if got := preflight(t, s, prodOrigin).Header.Get("Access-Control-Allow-Origin"); got != prodOrigin {
		t.Errorf("prod origin: Allow-Origin %q", got)
	}
	for _, origin := range []string{devOrigin, stagingOrigin, vercelOrigin} {
		if got := preflight(t, s, origin).Header.Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("origin %s: Allow-Origin %q, want none", origin, got)
		}
	}
}

func TestCookies_DevWithHTTPSRedirectUsesNoneAndSecure(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t, apptest.WithGoogleRedirectURL(httpsRedirect))
	s.SeedUser(t, "member@example.com")

	login := s.Do(t, http.MethodGet, "/v1/auth/google/login", nil)
	assertCookie(t, login, "imf_oauth", http.SameSiteNoneMode, true)

	cb := s.FinishGoogleLogin(t, s.StartGoogleLogin(t, "other"), memberClaims())
	assertCookie(t, cb, "imf_session", http.SameSiteNoneMode, true)
	assertCookie(t, cb, "imf_oauth", http.SameSiteNoneMode, true)

	out := s.Do(t, http.MethodPost, "/v1/auth/logout", nil)
	assertCookie(t, out, "imf_session", http.SameSiteNoneMode, true)
	assertCookie(t, out, "imf_signup", http.SameSiteNoneMode, true)
}

func TestCookies_DevWithHTTPRedirectUsesLaxWithoutSecure(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t, apptest.WithGoogleRedirectURL("http://localhost:8080/v1/auth/callback/google"))
	s.SeedUser(t, "member@example.com")

	login := s.Do(t, http.MethodGet, "/v1/auth/google/login", nil)
	assertCookie(t, login, "imf_oauth", http.SameSiteLaxMode, false)

	cb := s.FinishGoogleLogin(t, s.StartGoogleLogin(t, "other"), memberClaims())
	assertCookie(t, cb, "imf_session", http.SameSiteLaxMode, false)
	assertCookie(t, cb, "imf_oauth", http.SameSiteLaxMode, false)

	out := s.Do(t, http.MethodPost, "/v1/auth/logout", nil)
	assertCookie(t, out, "imf_session", http.SameSiteLaxMode, false)
	assertCookie(t, out, "imf_signup", http.SameSiteLaxMode, false)
}

func TestCookies_ProdUsesLaxAndSecure(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t, apptest.WithEnv(config.EnvProd), apptest.WithGoogleRedirectURL(httpsRedirect))
	out := s.Do(t, http.MethodPost, "/v1/auth/logout", nil)
	assertCookie(t, out, "imf_session", http.SameSiteLaxMode, true)
	assertCookie(t, out, "imf_signup", http.SameSiteLaxMode, true)
}

func memberClaims() auth.Claims {
	return auth.Claims{Email: "member@example.com", EmailVerified: true}
}

func originHeader(origin string) http.Header {
	if origin == "" {
		return nil
	}
	return http.Header{"Origin": {origin}}
}

func preflight(t *testing.T, s *apptest.Server, origin string) *apptest.Response {
	t.Helper()
	resp := s.DoWithHeader(t, http.MethodOptions, "/v1/admin/settings", nil, http.Header{
		"Origin":                         {origin},
		"Access-Control-Request-Method":  {http.MethodPatch},
		"Access-Control-Request-Headers": {"Content-Type"},
	})
	if resp.StatusCode >= http.StatusInternalServerError {
		t.Fatalf("preflight from %s: status %d, body %s", origin, resp.StatusCode, resp.Body)
	}
	return resp
}

func assertCookie(t *testing.T, resp *apptest.Response, name string, sameSite http.SameSite, secure bool) {
	t.Helper()
	c := resp.Cookie(name)
	if c == nil {
		t.Errorf("no %s cookie", name)
		return
	}
	if c.SameSite != sameSite || c.Secure != secure || !c.HttpOnly {
		t.Errorf("%s cookie SameSite=%v Secure=%v HttpOnly=%v, want SameSite=%v Secure=%v HttpOnly=true", name, c.SameSite, c.Secure, c.HttpOnly, sameSite, secure)
	}
}

func signInAdmin(t *testing.T, s *apptest.Server) {
	t.Helper()
	const email = "admin@example.com"
	s.SeedUser(t, email)
	if _, err := s.Pool.Exec(context.Background(), "UPDATE users SET role = 'admin'::role WHERE email = $1", email); err != nil {
		t.Fatalf("make admin: %v", err)
	}
	s.LoginAs(t, email)
}

func rewardPageOpen(t *testing.T, s *apptest.Server) bool {
	t.Helper()
	var open bool
	if err := s.Pool.QueryRow(context.Background(), "SELECT reward_page_open FROM site_settings WHERE id = 1").Scan(&open); err != nil {
		t.Fatalf("read reward_page_open: %v", err)
	}
	return open
}
