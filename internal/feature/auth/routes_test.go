package auth_test

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
)

const loginFailed = apptest.FrontendURL + "/login?error=LOGIN_FAILED"

func TestLogin_RedirectsToGoogle(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	resp := s.Do(t, http.MethodGet, "/v1/auth/google/login", nil)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	if loc.Query().Get("state") == "" || loc.Query().Has("hd") {
		t.Errorf("location %s, want a state and no hd", loc)
	}
	c := resp.Cookie("imf_oauth")
	if c == nil || !c.HttpOnly || c.Path != "/v1/auth" || c.SameSite != http.SameSiteLaxMode {
		t.Errorf("oauth cookie %+v", c)
	}
}

func TestLogin_StudentAccountAsksGoogleForTheStudentDomain(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	resp := s.Do(t, http.MethodGet, "/v1/auth/google/login?account=student", nil)
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	if hd := loc.Query().Get("hd"); hd != "student.chula.ac.th" {
		t.Errorf("hd %q, want student.chula.ac.th", hd)
	}
}

func TestLogin_UnknownAccountType(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	resp := s.Do(t, http.MethodGet, "/v1/auth/google/login?account=admin", nil)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestCallback_Failures(t *testing.T) {
	t.Parallel()
	student := "6930012321@student.chula.ac.th"
	tests := []struct {
		name   string
		claims auth.Claims
		want   string
	}{
		{"email not verified", auth.Claims{Email: "someone@gmail.com"}, loginFailed},
		{"no email", auth.Claims{EmailVerified: true}, loginFailed},
		{"student email outside the Chula workspace", auth.Claims{Email: student, EmailVerified: true}, loginFailed},
		{"staff email outside the Chula workspace", auth.Claims{Email: "someone@chula.ac.th", EmailVerified: true}, loginFailed},
		{
			"student email without a student id",
			auth.Claims{Email: "somchai@student.chula.ac.th", EmailVerified: true, HostedDomain: "student.chula.ac.th"},
			apptest.FrontendURL + "/login?error=STUDENT_ID_INVALID",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			resp := s.GoogleLogin(t, tt.claims)
			assertRedirect(t, resp, tt.want)
			assertNoCookie(t, resp, "imf_session")
			assertNoCookie(t, resp, "imf_signup")
		})
	}
}

func TestCallback_StateMismatch(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	state := s.StartGoogleLogin(t, "other")
	q := url.Values{"code": {s.OIDC.Grant(t, state, verified("someone@gmail.com"))}, "state": {"forged-state"}}
	resp := s.Do(t, http.MethodGet, "/v1/auth/callback/google?"+q.Encode(), nil)
	assertRedirect(t, resp, loginFailed)
}

func TestCallback_NoOAuthCookie(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	state := s.StartGoogleLogin(t, "other")
	resetCookies(t, s)
	resp := s.FinishGoogleLogin(t, state, verified("someone@gmail.com"))
	assertRedirect(t, resp, loginFailed)
}

func TestCallback_UserCancelledAtGoogle(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	state := s.StartGoogleLogin(t, "other")
	resp := s.Do(t, http.MethodGet, "/v1/auth/callback/google?error=access_denied&state="+url.QueryEscape(state), nil)
	assertRedirect(t, resp, loginFailed)
}

func TestCallback_GoogleRejectsCode(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	state := s.StartGoogleLogin(t, "other")
	q := url.Values{"code": {"not-issued"}, "state": {state}}
	resp := s.Do(t, http.MethodGet, "/v1/auth/callback/google?"+q.Encode(), nil)
	assertRedirect(t, resp, loginFailed)
}

func TestCallback_ReplayAfterSuccess(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	s.SeedUser(t, "someone@gmail.com")
	state := s.StartGoogleLogin(t, "other")
	assertRedirect(t, s.FinishGoogleLogin(t, state, verified("someone@gmail.com")), apptest.FrontendURL+"/")
	resp := s.FinishGoogleLogin(t, state, verified("someone@gmail.com"))
	assertRedirect(t, resp, loginFailed)
}

func TestCallback_DatabaseDown(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	state := s.StartGoogleLogin(t, "other")
	s.Pool.Close()
	resp := s.FinishGoogleLogin(t, state, verified("someone@gmail.com"))
	assertRedirect(t, resp, loginFailed)
	assertNoCookie(t, resp, "imf_session")
	assertNoCookie(t, resp, "imf_signup")
}

func TestCallback_NewUserGoesToSignup(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openRounds(t, s, "round_eng_open")
	resp := s.GoogleLogin(t, auth.Claims{
		Email:         "6930012321@student.chula.ac.th",
		EmailVerified: true,
		HostedDomain:  "student.chula.ac.th",
	})
	assertRedirect(t, resp, apptest.FrontendURL+"/register")
	if c := resp.Cookie("imf_signup"); c == nil || c.Value == "" || !c.HttpOnly {
		t.Errorf("signup cookie %+v", c)
	}
	if me := s.Do(t, http.MethodGet, "/v1/me", nil); me.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET /me status %d, want 401 before sign-up", me.StatusCode)
	}
	assertSignupEvents(t, s, "student to_form")
}

func TestCallback_NewUserWhoseRoundIsClosed(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		claims    auth.Claims
		open      []string
		wantEvent string
	}{
		{"eng student while registration is closed", auth.Claims{Email: "6930012321@student.chula.ac.th", EmailVerified: true, HostedDomain: "student.chula.ac.th"}, nil, "student closed"},
		{"chula staff account in the chula round", auth.Claims{Email: "someone@chula.ac.th", EmailVerified: true, HostedDomain: "chula.ac.th"}, []string{"round_eng_open", "round_chula_open"}, "staff closed"},
		{"gmail in the chula round", verified("someone@gmail.com"), []string{"round_eng_open", "round_chula_open"}, "external closed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			openRounds(t, s, tt.open...)
			resp := s.GoogleLogin(t, tt.claims)
			assertRedirect(t, resp, apptest.FrontendURL+"/login?error=REGISTRATION_CLOSED")
			assertNoCookie(t, resp, "imf_signup")
			assertNoCookie(t, resp, "imf_session")
			assertSignupEvents(t, s, tt.wantEvent)
		})
	}
}

func TestCallback_KnownUserSignsIn(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	s.SeedUser(t, "someone@gmail.com")
	resp := s.GoogleLogin(t, verified("SomeOne@Gmail.com"))
	assertRedirect(t, resp, apptest.FrontendURL+"/")
	if c := resp.Cookie("imf_session"); c == nil || c.Value == "" || !c.HttpOnly || c.MaxAge != 7*24*60*60 {
		t.Errorf("session cookie %+v", c)
	}
	if me := s.Do(t, http.MethodGet, "/v1/me", nil); me.StatusCode != http.StatusOK {
		t.Errorf("GET /me status %d, body %s", me.StatusCode, me.Body)
	}
	assertSignupEvents(t, s)
}

func TestSession_TamperedCookieIsIgnored(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	s.SeedUser(t, "someone@gmail.com")
	s.LoginAs(t, "someone@gmail.com")
	u, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range s.Client.Jar.Cookies(u) {
		if c.Name == "imf_session" {
			c.Value = "x" + c.Value
			s.Client.Jar.SetCookies(u, []*http.Cookie{c})
		}
	}
	resp := s.Do(t, http.MethodGet, "/v1/me", nil)
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestLogout(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	s.SeedUser(t, "someone@gmail.com")
	s.LoginAs(t, "someone@gmail.com")
	resp := s.Do(t, http.MethodPost, "/v1/auth/logout", nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if c := resp.Cookie("imf_session"); c == nil || c.MaxAge >= 0 {
		t.Errorf("session cookie %+v, want it cleared", c)
	}
	if me := s.Do(t, http.MethodGet, "/v1/me", nil); me.StatusCode != http.StatusUnauthorized {
		t.Errorf("GET /me status %d after logout, want 401", me.StatusCode)
	}
}

func TestLogout_WithoutSession(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	resp := s.Do(t, http.MethodPost, "/v1/auth/logout", nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestCallback_GetsTwentySecondBudget(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	state := s.StartGoogleLogin(t, "other")
	start := time.Now()
	s.FinishGoogleLogin(t, state, auth.Claims{Email: "someone@gmail.com", EmailVerified: true})
	deadline := s.OIDC.ExchangeDeadline()
	if deadline.IsZero() {
		t.Fatal("Google exchange ran without a deadline")
	}
	if budget := deadline.Sub(start); budget < 18*time.Second || budget > 21*time.Second {
		t.Errorf("callback budget %v, want about 20s", budget)
	}
}

func verified(email string) auth.Claims {
	return auth.Claims{Email: email, EmailVerified: true}
}

func assertRedirect(t *testing.T, resp *apptest.Response, want string) {
	t.Helper()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if got := resp.Header.Get("Location"); got != want {
		t.Errorf("redirect to %q, want %q", got, want)
	}
}

func assertNoCookie(t *testing.T, resp *apptest.Response, name string) {
	t.Helper()
	if c := resp.Cookie(name); c != nil && c.Value != "" {
		t.Errorf("cookie %s set to %q, want none", name, c.Value)
	}
}

func resetCookies(t *testing.T, s *apptest.Server) {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Client.Jar = jar
}

func openRounds(t *testing.T, s *apptest.Server, columns ...string) {
	t.Helper()
	for _, c := range columns {
		if _, err := s.Pool.Exec(context.Background(), "UPDATE site_settings SET "+c+" = true WHERE id = 1"); err != nil {
			t.Fatalf("open %s: %v", c, err)
		}
	}
}

func assertSignupEvents(t *testing.T, s *apptest.Server, want ...string) {
	t.Helper()
	rows, err := s.Pool.Query(context.Background(), `
SELECT account_kind::text || ' ' || outcome::text
FROM signup_events ORDER BY id`)
	if err != nil {
		t.Fatalf("read signup events: %v", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("read signup events: %v", err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("signup events %q, want %q", got, want)
	}
}
