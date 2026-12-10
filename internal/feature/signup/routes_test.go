package signup_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
)

type profile struct {
	Email         string  `json:"email"`
	UserType      string  `json:"userType"`
	UserTypeOther *string `json:"userTypeOther"`
	StudentID     *string `json:"studentId"`
	Year          *int    `json:"year"`
	Faculty       *string `json:"faculty"`
	EngGroup      *string `json:"engGroup"`
	FirstName     string  `json:"firstName"`
	Nickname      *string `json:"nickname"`
	InviteCode    string  `json:"inviteCode"`
	Role          string  `json:"role"`
}

const engEmail = "6930012321@student.chula.ac.th"

func TestSignup_WithoutGoogleSignIn(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	resp := s.Do(t, http.MethodPost, "/api/v1/signup", engForm())
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestSignup_WithoutGoogleSignInInvalidBodyIsUnauthorized(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	form := engForm()
	form["phone"] = "12345"
	resp := s.Do(t, http.MethodPost, "/api/v1/signup", form)
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestSignup_RegistrationClosed(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	startSignup(t, s, engEmail)
	resp := s.Do(t, http.MethodPost, "/api/v1/signup", engForm())
	if resp.StatusCode != http.StatusForbidden || resp.Code(t) != "REGISTRATION_CLOSED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestSignup_InvalidBody(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(map[string]any)
	}{
		{"no pdpa consent", func(f map[string]any) { f["pdpaConsent"] = false }},
		{"bad phone", func(f map[string]any) { f["phone"] = "12345" }},
		{"missing first name", func(f map[string]any) { delete(f, "firstName") }},
		{"eng student without a group", func(f map[string]any) { delete(f, "engGroup") }},
		{"chula account picking a user type", func(f map[string]any) { f["userType"] = "other" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			openRounds(t, s, "round_eng_open")
			startSignup(t, s, engEmail)
			form := engForm()
			tt.change(form)
			resp := s.Do(t, http.MethodPost, "/api/v1/signup", form)
			if resp.StatusCode != http.StatusUnprocessableEntity {
				t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
			}
		})
	}
}

func TestSignup_AlreadySignedUp(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openRounds(t, s, "round_chula_open", "round_external_open")
	startSignup(t, s, "someone@gmail.com")
	s.SeedUser(t, "someone@gmail.com")
	form := map[string]any{
		"firstName": "Somchai", "lastName": "Jaidee", "phone": "0812345678", "gender": "male",
		"userType": "chula_alumni", "pdpaConsent": true,
	}
	resp := s.Do(t, http.MethodPost, "/api/v1/signup", form)
	if resp.StatusCode != http.StatusConflict || resp.Code(t) != "ALREADY_SIGNED_UP" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestSignup_EngStudent(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openRounds(t, s, "round_eng_open")
	startSignup(t, s, engEmail)

	resp := s.Do(t, http.MethodPost, "/api/v1/signup", engForm())
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if c := resp.Cookie("imf_session"); c == nil || c.Value == "" {
		t.Errorf("session cookie %+v, want it set", c)
	}
	if c := resp.Cookie("imf_signup"); c == nil || c.MaxAge >= 0 {
		t.Errorf("signup cookie %+v, want it cleared", c)
	}
	got := decode(t, resp)
	if got.Email != engEmail || got.UserType != "eng_student" || deref(got.StudentID) != "6930012321" ||
		deref(got.Faculty) != "21" || got.Year == nil || *got.Year != 1 || deref(got.EngGroup) != "Dog" ||
		got.Nickname != nil || got.Role != "user" || len(got.InviteCode) != 6 {
		t.Errorf("profile %+v", got)
	}

	var round string
	if err := s.Pool.QueryRow(context.Background(), "SELECT round FROM users WHERE email = $1", engEmail).Scan(&round); err != nil {
		t.Fatalf("read round: %v", err)
	}
	if round != "eng" {
		t.Errorf("round %q, want eng", round)
	}

	me := s.Do(t, http.MethodGet, "/api/v1/me", nil)
	if me.StatusCode != http.StatusOK || decode(t, me).Email != engEmail {
		t.Errorf("GET /me status %d, body %s", me.StatusCode, me.Body)
	}
	if again := s.Do(t, http.MethodPost, "/api/v1/signup", engForm()); again.StatusCode != http.StatusUnauthorized {
		t.Errorf("second sign-up status %d, want 401 once the signup cookie is cleared", again.StatusCode)
	}
}

func TestSignup_Gmail(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openRounds(t, s, "round_chula_open", "round_external_open")
	startSignup(t, s, "someone@gmail.com")
	resp := s.Do(t, http.MethodPost, "/api/v1/signup", map[string]any{
		"firstName": "Somchai", "lastName": "Jaidee", "nickname": "Chai", "phone": "0812345678", "gender": "male",
		"userType": "other", "userTypeOther": "Parent", "pdpaConsent": true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	got := decode(t, resp)
	if got.UserType != "other" || deref(got.UserTypeOther) != "Parent" || got.StudentID != nil || got.Year != nil ||
		got.EngGroup != nil || deref(got.Nickname) != "Chai" {
		t.Errorf("profile %+v", got)
	}
}

func TestSignupPrefill_WithoutGoogleSignIn(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	resp := s.Do(t, http.MethodGet, "/api/v1/signup/prefill", nil)
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestSignupPrefill(t *testing.T) {
	t.Parallel()
	tests := []struct {
		email       string
		wantType    *string
		wantCanPick bool
		wantFaculty *string
	}{
		{engEmail, ptr("eng_student"), false, ptr("21")},
		{"6930012322@student.chula.ac.th", ptr("chula_student"), false, ptr("22")},
		{"someone@chula.ac.th", ptr("chula_staff"), true, nil},
		{"someone@gmail.com", nil, true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.email, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			startSignup(t, s, tt.email)
			resp := s.Do(t, http.MethodGet, "/api/v1/signup/prefill", nil)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
			}
			var got struct {
				Email           string  `json:"email"`
				UserType        *string `json:"userType"`
				CanPickUserType bool    `json:"canPickUserType"`
				StudentID       *string `json:"studentId"`
				Faculty         *string `json:"faculty"`
			}
			if err := json.Unmarshal(resp.Body, &got); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if got.Email != tt.email || deref(got.UserType) != deref(tt.wantType) || got.CanPickUserType != tt.wantCanPick ||
				deref(got.Faculty) != deref(tt.wantFaculty) || (got.StudentID == nil) != (tt.wantFaculty == nil) {
				t.Errorf("prefill %+v", got)
			}
		})
	}
}

func TestSignup_GmailPickingChulaStaff(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openRounds(t, s, "round_chula_open", "round_external_open")
	startSignup(t, s, "someone@gmail.com")
	resp := s.Do(t, http.MethodPost, "/api/v1/signup", map[string]any{
		"firstName": "Somchai", "lastName": "Jaidee", "phone": "0812345678", "gender": "male",
		"userType": "chula_staff", "pdpaConsent": true,
	})
	if resp.StatusCode != http.StatusCreated || decode(t, resp).UserType != "chula_staff" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func ptr(s string) *string { return &s }

func startSignup(t *testing.T, s *apptest.Server, email string) {
	t.Helper()
	claims := auth.Claims{Email: email, EmailVerified: true}
	_, claims.HostedDomain, _ = strings.Cut(email, "@")
	if claims.HostedDomain != "student.chula.ac.th" && claims.HostedDomain != "chula.ac.th" {
		claims.HostedDomain = ""
	}
	resp := s.GoogleLogin(t, claims)
	if resp.Header.Get("Location") != apptest.FrontendURL+"/register" {
		t.Fatalf("google login redirected to %q, want the sign-up page", resp.Header.Get("Location"))
	}
}

func engForm() map[string]any {
	return map[string]any{
		"firstName":   "สมชาย",
		"lastName":    "ใจดี",
		"nickname":    "",
		"phone":       "0812345678",
		"gender":      "male",
		"engGroup":    "Dog",
		"pdpaConsent": true,
	}
}

func openRounds(t *testing.T, s *apptest.Server, columns ...string) {
	t.Helper()
	for _, c := range columns {
		if _, err := s.Pool.Exec(context.Background(), "UPDATE site_settings SET "+c+" = true WHERE id = 1"); err != nil {
			t.Fatalf("open %s: %v", c, err)
		}
	}
}

func decode(t *testing.T, resp *apptest.Response) profile {
	t.Helper()
	var p profile
	if err := json.Unmarshal(resp.Body, &p); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	return p
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
