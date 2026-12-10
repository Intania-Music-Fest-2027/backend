package dashboard_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
)

const settingsPath = "/api/v1/admin/settings"

type settingsBody struct {
	RegistrationPhase string `json:"registrationPhase"`
	GroupRankPageOpen bool   `json:"groupRankPageOpen"`
	RewardPageOpen    bool   `json:"rewardPageOpen"`
}

type storedSettings struct {
	Eng, Chula, External bool
	GroupRank, Reward    bool
}

func TestSettings_SignedOut(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)

	resp := s.Do(t, http.MethodGet, settingsPath, nil)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if code := resp.Code(t); code != "UNAUTHORIZED" {
		t.Errorf("code %q, want UNAUTHORIZED", code)
	}
}

func TestSettings_NotAdmin(t *testing.T) {
	t.Parallel()
	for _, role := range []string{"user", "staff"} {
		t.Run(role, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, role)

			resp := s.Do(t, http.MethodGet, settingsPath, nil)

			if resp.StatusCode != http.StatusForbidden {
				t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
			}
			if code := resp.Code(t); code != "FORBIDDEN" {
				t.Errorf("code %q, want FORBIDDEN", code)
			}
		})
	}
}

func TestSettings_AccountDeleted(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	if _, err := s.Pool.Exec(context.Background(), "DELETE FROM users WHERE email = $1", "admin@example.com"); err != nil {
		t.Fatalf("delete admin: %v", err)
	}

	resp := s.Do(t, http.MethodGet, settingsPath, nil)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if code := resp.Code(t); code != "UNAUTHORIZED" {
		t.Errorf("code %q, want UNAUTHORIZED", code)
	}
}

func TestSettings_DatabaseDown(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	s.Pool.Close()

	resp := patchRaw(t, s, `{"registrationPhase":"open"}`)

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if code := resp.Code(t); code != "INTERNAL_ERROR" {
		t.Errorf("code %q, want INTERNAL_ERROR", code)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("content type %q, want application/problem+json", ct)
	}
	body := strings.ToLower(string(resp.Body))
	for _, leak := range []string{"pgx", "postgres", "closed pool", "sqlstate"} {
		if strings.Contains(body, leak) {
			t.Errorf("body %s leaks %q", resp.Body, leak)
		}
	}
}

func TestSettings_PatchInvalidBodyChecksAdminFirst(t *testing.T) {
	t.Parallel()
	const invalid = `{"registrationPhase":"open"}`
	tests := []struct {
		name     string
		setup    func(t *testing.T, s *apptest.Server)
		wantCode int
		want     string
	}{
		{"signed out", func(*testing.T, *apptest.Server) {}, http.StatusUnauthorized, "UNAUTHORIZED"},
		{"user", func(t *testing.T, s *apptest.Server) { signIn(t, s, "user") }, http.StatusForbidden, "FORBIDDEN"},
		{"staff", func(t *testing.T, s *apptest.Server) { signIn(t, s, "staff") }, http.StatusForbidden, "FORBIDDEN"},
		{"deleted admin", func(t *testing.T, s *apptest.Server) {
			signIn(t, s, "admin")
			if _, err := s.Pool.Exec(context.Background(), "DELETE FROM users WHERE email = $1", "admin@example.com"); err != nil {
				t.Fatalf("delete admin: %v", err)
			}
		}, http.StatusUnauthorized, "UNAUTHORIZED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			tt.setup(t, s)

			resp := patchRaw(t, s, invalid)

			if resp.StatusCode != tt.wantCode {
				t.Fatalf("status %d, want %d, body %s", resp.StatusCode, tt.wantCode, resp.Body)
			}
			if code := resp.Code(t); code != tt.want {
				t.Errorf("code %q, want %s", code, tt.want)
			}
			if ct := resp.Header.Get("Content-Type"); ct != "application/problem+json" {
				t.Errorf("content type %q, want application/problem+json", ct)
			}
			if got := readStored(t, s); got != (storedSettings{}) {
				t.Errorf("stored %+v, want the defaults", got)
			}
		})
	}
}

func TestSettings_PatchInvalid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
	}{
		{"unknown phase", `{"registrationPhase":"open"}`},
		{"empty phase", `{"registrationPhase":""}`},
		{"upper-case phase", `{"registrationPhase":"ALL"}`},
		{"a valid field does not save the invalid one", `{"rewardPageOpen":true,"registrationPhase":"nope"}`},
		{"unknown field", `{"registrationPhase":"all","extra":true}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, "admin")

			resp := patchRaw(t, s, tt.body)

			if resp.StatusCode != http.StatusUnprocessableEntity {
				t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
			}
			if code := resp.Code(t); code != "VALIDATION_FAILED" {
				t.Errorf("code %q, want VALIDATION_FAILED", code)
			}
			if got := readStored(t, s); got != (storedSettings{}) {
				t.Errorf("stored %+v, want the defaults", got)
			}
		})
	}
}

func TestSettings_GetDefaults(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")

	got := getSettings(t, s)

	if want := (settingsBody{RegistrationPhase: "closed"}); got != want {
		t.Errorf("settings %+v, want %+v", got, want)
	}
}

func TestSettings_GetExternalOnlyIsClosed(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	writeStored(t, s, storedSettings{External: true, GroupRank: true, Reward: true})

	got := getSettings(t, s)

	want := settingsBody{RegistrationPhase: "closed", GroupRankPageOpen: true, RewardPageOpen: true}
	if got != want {
		t.Errorf("settings %+v, want %+v", got, want)
	}
}

func TestSettings_PatchEachPhase(t *testing.T) {
	t.Parallel()
	tests := []struct {
		phase string
		want  storedSettings
	}{
		{"closed", storedSettings{}},
		{"eng", storedSettings{Eng: true}},
		{"chula", storedSettings{Eng: true, Chula: true}},
		{"all", storedSettings{Eng: true, Chula: true, External: true}},
	}
	for _, tt := range tests {
		t.Run(tt.phase, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, "admin")
			writeStored(t, s, storedSettings{Eng: !tt.want.Eng, Chula: !tt.want.Chula, External: !tt.want.External})

			got := patchSettings(t, s, map[string]any{"registrationPhase": tt.phase})

			if got.RegistrationPhase != tt.phase {
				t.Errorf("response phase %q, want %q", got.RegistrationPhase, tt.phase)
			}
			if stored := readStored(t, s); stored != tt.want {
				t.Errorf("stored %+v, want %+v", stored, tt.want)
			}
			if again := getSettings(t, s); again != got {
				t.Errorf("GET %+v differs from the PATCH response %+v", again, got)
			}
		})
	}
}

func TestSettings_PatchOnePageSwitch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body map[string]any
		want settingsBody
	}{
		{"group rank on", map[string]any{"groupRankPageOpen": true}, settingsBody{"chula", true, false}},
		{"reward on keeps group rank", map[string]any{"rewardPageOpen": true}, settingsBody{"chula", true, true}},
		{"both off", map[string]any{"groupRankPageOpen": false, "rewardPageOpen": false}, settingsBody{"chula", false, false}},
		{"phase only keeps the pages", map[string]any{"registrationPhase": "eng"}, settingsBody{"eng", true, false}},
		{"empty body changes nothing", map[string]any{}, settingsBody{"chula", true, false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, "admin")
			writeStored(t, s, storedSettings{Eng: true, Chula: true, GroupRank: true})

			got := patchSettings(t, s, tt.body)

			if got != tt.want {
				t.Errorf("response %+v, want %+v", got, tt.want)
			}
			if again := getSettings(t, s); again != tt.want {
				t.Errorf("GET %+v, want %+v", again, tt.want)
			}
		})
	}
}

func TestSettings_PatchNullKeepsCurrentValues(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	start := storedSettings{Eng: true, Chula: true, GroupRank: true, Reward: true}
	writeStored(t, s, start)

	resp := patchRaw(t, s, `{"registrationPhase":null,"groupRankPageOpen":null,"rewardPageOpen":null}`)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if got := readStored(t, s); got != start {
		t.Errorf("stored %+v, want %+v", got, start)
	}
}

func TestSettings_PatchSwitchesKeepRounds(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	odd := storedSettings{Chula: true, External: true}
	writeStored(t, s, odd)

	patchSettings(t, s, map[string]any{"rewardPageOpen": true})

	want := odd
	want.Reward = true
	if got := readStored(t, s); got != want {
		t.Errorf("stored %+v, want %+v", got, want)
	}
}

func TestSettings_PatchSetsUpdatedAt(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	before := readUpdatedAt(t, s)

	patchSettings(t, s, map[string]any{"registrationPhase": "eng"})

	if after := readUpdatedAt(t, s); !after.After(before) {
		t.Errorf("updated_at %v, want it after %v", after, before)
	}
}

func TestSettings_PatchChangesSignup(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	const alumni = "alumni@gmail.com"
	form := map[string]any{
		"firstName": "Somchai", "lastName": "Jaidee", "phone": "0812345678", "gender": "male",
		"userType": "chula_alumni", "pdpaConsent": true,
	}

	patchSettings(t, s, map[string]any{"registrationPhase": "chula"})
	startSignup(t, s, alumni)
	resp := s.Do(t, http.MethodPost, "/api/v1/signup", form)
	if resp.StatusCode != http.StatusForbidden || resp.Code(t) != "REGISTRATION_CLOSED" {
		t.Fatalf("chula phase: status %d, body %s", resp.StatusCode, resp.Body)
	}

	s.LoginAs(t, "admin@example.com")
	patchSettings(t, s, map[string]any{"registrationPhase": "all"})
	startSignup(t, s, alumni)
	resp = s.Do(t, http.MethodPost, "/api/v1/signup", form)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("all phase: status %d, body %s", resp.StatusCode, resp.Body)
	}
	var round string
	err := s.Pool.QueryRow(context.Background(), "SELECT round::text FROM users WHERE email = $1", alumni).Scan(&round)
	if err != nil || round != "external" {
		t.Errorf("round %q, error %v, want external", round, err)
	}
}

func TestSettings_PatchChangesRank(t *testing.T) {
	t.Parallel()
	tests := []struct {
		phase string
		page  bool
		want  int
	}{
		{"closed", true, http.StatusForbidden},
		{"closed", false, http.StatusForbidden},
		{"eng", true, http.StatusOK},
		{"eng", false, http.StatusForbidden},
		{"chula", true, http.StatusForbidden},
		{"chula", false, http.StatusForbidden},
		{"all", true, http.StatusForbidden},
		{"all", false, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("phase %s, page open %t", tt.phase, tt.page), func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, "admin")
			patchSettings(t, s, map[string]any{"registrationPhase": tt.phase, "groupRankPageOpen": tt.page})

			resp := s.Do(t, http.MethodGet, "/api/v1/rank/groups", nil)

			if resp.StatusCode != tt.want {
				t.Fatalf("status %d, want %d, body %s", resp.StatusCode, tt.want, resp.Body)
			}
			if tt.want == http.StatusForbidden {
				if code := resp.Code(t); code != "RANK_CLOSED" {
					t.Errorf("code %q, want RANK_CLOSED", code)
				}
			}
		})
	}
}

func getSettings(t *testing.T, s *apptest.Server) settingsBody {
	t.Helper()
	resp := s.Do(t, http.MethodGet, settingsPath, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status %d, body %s", settingsPath, resp.StatusCode, resp.Body)
	}
	return decodeSettings(t, resp)
}

func patchSettings(t *testing.T, s *apptest.Server, body map[string]any) settingsBody {
	t.Helper()
	resp := s.Do(t, http.MethodPatch, settingsPath, body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH %s: status %d, body %s", settingsPath, resp.StatusCode, resp.Body)
	}
	return decodeSettings(t, resp)
}

func patchRaw(t *testing.T, s *apptest.Server, body string) *apptest.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPatch, s.URL+settingsPath, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.Client.Do(req)
	if err != nil {
		t.Fatalf("PATCH %s: %v", settingsPath, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return &apptest.Response{StatusCode: resp.StatusCode, Header: resp.Header, Body: b}
}

func decodeSettings(t *testing.T, resp *apptest.Response) settingsBody {
	t.Helper()
	var out settingsBody
	if err := json.Unmarshal(resp.Body, &out); err != nil {
		t.Fatalf("decode body %s: %v", resp.Body, err)
	}
	return out
}

func writeStored(t *testing.T, s *apptest.Server, v storedSettings) {
	t.Helper()
	_, err := s.Pool.Exec(context.Background(), `
UPDATE site_settings SET round_eng_open = $1, round_chula_open = $2, round_external_open = $3,
    group_rank_page_open = $4, reward_page_open = $5 WHERE id = 1`,
		v.Eng, v.Chula, v.External, v.GroupRank, v.Reward)
	if err != nil {
		t.Fatalf("write site_settings: %v", err)
	}
}

func readStored(t *testing.T, s *apptest.Server) storedSettings {
	t.Helper()
	var v storedSettings
	err := s.Pool.QueryRow(context.Background(), `
SELECT round_eng_open, round_chula_open, round_external_open, group_rank_page_open, reward_page_open
FROM site_settings WHERE id = 1`).Scan(&v.Eng, &v.Chula, &v.External, &v.GroupRank, &v.Reward)
	if err != nil {
		t.Fatalf("read site_settings: %v", err)
	}
	return v
}

func readUpdatedAt(t *testing.T, s *apptest.Server) time.Time {
	t.Helper()
	var at time.Time
	if err := s.Pool.QueryRow(context.Background(), "SELECT updated_at FROM site_settings WHERE id = 1").Scan(&at); err != nil {
		t.Fatalf("read updated_at: %v", err)
	}
	return at
}

func startSignup(t *testing.T, s *apptest.Server, email string) {
	t.Helper()
	resp := s.GoogleLogin(t, auth.Claims{Email: email, EmailVerified: true})
	if resp.Header.Get("Location") != apptest.FrontendURL+"/register" {
		t.Fatalf("google login redirected to %q, want the sign-up page", resp.Header.Get("Location"))
	}
}
