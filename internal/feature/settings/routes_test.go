package settings_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
)

type toggles struct {
	RoundEngOpen      bool `json:"roundEngOpen"`
	RoundChulaOpen    bool `json:"roundChulaOpen"`
	RoundExternalOpen bool `json:"roundExternalOpen"`
	GroupRankPageOpen bool `json:"groupRankPageOpen"`
	RewardPageOpen    bool `json:"rewardPageOpen"`
}

var toggleKeys = []string{"groupRankPageOpen", "rewardPageOpen", "roundChulaOpen", "roundEngOpen", "roundExternalOpen"}

func TestSettings_PublicWithoutSession(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	resp := s.Do(t, http.MethodGet, "/api/v1/settings", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if got := resp.Header.Get("Cache-Control"); got != "public, max-age=5" {
		t.Errorf("Cache-Control %q", got)
	}
	body := decodeData(t, resp)
	if keys := sortedKeys(body); !slices.Equal(keys, toggleKeys) {
		t.Errorf("keys %v, want %v", keys, toggleKeys)
	}
	for k, v := range body {
		if v != false {
			t.Errorf("%s = %v, want false by default", k, v)
		}
	}
}

func TestAdminSettings_SignedOut(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	requests := map[string]any{http.MethodGet: nil, http.MethodPatch: map[string]any{"roundEngOpen": true}}
	for method, body := range requests {
		resp := s.Do(t, method, "/api/v1/admin/settings", body)
		if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
			t.Errorf("%s: status %d, body %s", method, resp.StatusCode, resp.Body)
		}
	}
	if got := dbToggles(t, s.Pool); got != (toggles{}) {
		t.Errorf("settings changed: %+v", got)
	}
}

func TestAdminSettings_NotAdmin(t *testing.T) {
	t.Parallel()
	for _, role := range []string{"user", "staff"} {
		t.Run(role, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, role)
			requests := map[string]any{http.MethodGet: nil, http.MethodPatch: map[string]any{"roundEngOpen": true}}
			for method, body := range requests {
				resp := s.Do(t, method, "/api/v1/admin/settings", body)
				if resp.StatusCode != http.StatusForbidden || resp.Code(t) != "FORBIDDEN" {
					t.Errorf("%s: status %d, body %s", method, resp.StatusCode, resp.Body)
				}
			}
			if got := dbToggles(t, s.Pool); got != (toggles{}) {
				t.Errorf("settings changed: %+v", got)
			}
		})
	}
}

func TestAdminSettings_PatchInvalidBody(t *testing.T) {
	t.Parallel()
	cases := map[string]map[string]any{
		"unknown field":            {"scanOpen": true},
		"unknown and known fields": {"roundEngOpen": true, "scanOpen": true},
		"empty":                    {},
		"not a boolean":            {"roundEngOpen": "yes"},
		"null":                     {"roundEngOpen": nil},
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, "admin")
			resp := s.Do(t, http.MethodPatch, "/api/v1/admin/settings", body)
			if resp.StatusCode != http.StatusUnprocessableEntity || resp.Code(t) != "VALIDATION_FAILED" {
				t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
			}
			var scanOpen bool
			if err := s.Pool.QueryRow(context.Background(), "SELECT scan_open FROM site_settings WHERE id = 1").Scan(&scanOpen); err != nil {
				t.Fatalf("read scan_open: %v", err)
			}
			if got := dbToggles(t, s.Pool); got != (toggles{}) || scanOpen {
				t.Errorf("settings changed: %+v, scan_open %v", got, scanOpen)
			}
		})
	}
}

func TestAdminSettings_PatchUpdatesOnlySentFields(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t, apptest.WithNow(time.Now()))
	signIn(t, s, "admin")
	setDB(t, s.Pool, "reward_page_open = true, scan_open = true")
	if got := publicToggles(t, s); got != (toggles{RewardPageOpen: true}) {
		t.Fatalf("public before patch %+v", got)
	}
	before := dbUpdatedAt(t, s.Pool)

	resp := s.Do(t, http.MethodPatch, "/api/v1/admin/settings", map[string]any{"roundEngOpen": true, "groupRankPageOpen": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	var out struct {
		toggles
		UpdatedAt time.Time `json:"updatedAt"`
	}
	if err := json.Unmarshal(resp.Body, &out); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	want := toggles{RoundEngOpen: true, GroupRankPageOpen: true, RewardPageOpen: true}
	if out.toggles != want {
		t.Errorf("response %+v, want %+v", out.toggles, want)
	}
	if after := dbUpdatedAt(t, s.Pool); !out.UpdatedAt.Equal(after) || !after.After(before) {
		t.Errorf("updatedAt %v, db updated_at %v, want the db value and later than %v", out.UpdatedAt, after, before)
	}
	if got := dbToggles(t, s.Pool); got != want {
		t.Errorf("db %+v, want %+v", got, want)
	}
	if got := publicToggles(t, s); got != want {
		t.Errorf("public right after patch %+v, want %+v (cache not invalidated)", got, want)
	}
}

func TestAdminSettings_PatchCanClose(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	setDB(t, s.Pool, "round_chula_open = true, round_external_open = true")
	patch(t, s, map[string]any{"roundExternalOpen": false})
	if got, want := dbToggles(t, s.Pool), (toggles{RoundChulaOpen: true}); got != want {
		t.Errorf("db %+v, want %+v", got, want)
	}
}

func TestAdminSettings_GetFullRow(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	setDB(t, s.Pool, "scan_open = true, registration_target = 5000")
	resp := s.Do(t, http.MethodGet, "/api/v1/admin/settings", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	body := decodeData(t, resp)
	if len(body) != 20 {
		t.Errorf("%d keys, want 20: %v", len(body), sortedKeys(body))
	}
	if body["scanOpen"] != true || body["registrationTarget"] != float64(5000) || body["engInviterPoints"] != float64(2) {
		t.Errorf("body %s", resp.Body)
	}
	if s, _ := body["updatedAt"].(string); s == "" {
		t.Errorf("updatedAt missing: %s", resp.Body)
	} else if _, err := time.Parse(time.RFC3339, s); err != nil {
		t.Errorf("updatedAt %q: %v", s, err)
	}
}

func TestAdminSettings_GetSkipsCache(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t, apptest.WithNow(time.Now()))
	signIn(t, s, "admin")
	if got := publicToggles(t, s); got != (toggles{}) {
		t.Fatalf("public before change %+v", got)
	}
	setDB(t, s.Pool, "reward_page_open = true")
	if got := publicToggles(t, s); got != (toggles{}) {
		t.Fatalf("public within the TTL %+v, want the cached all-false values", got)
	}
	resp := s.Do(t, http.MethodGet, "/api/v1/admin/settings", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if body := decodeData(t, resp); body["rewardPageOpen"] != true {
		t.Errorf("admin settings %s, want rewardPageOpen true from the database", resp.Body)
	}
}

func TestAdminSettings_PatchAppliesToSignUpRightAway(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t, apptest.WithNow(time.Now()))
	signIn(t, s, "admin")
	patch(t, s, map[string]any{"roundExternalOpen": true})

	startSignup(t, s, "someone@gmail.com")
	resp := s.Do(t, http.MethodPost, "/api/v1/signup", gmailForm())
	if resp.StatusCode != http.StatusForbidden || resp.Code(t) != "REGISTRATION_CLOSED" {
		t.Fatalf("external open but chula closed: status %d, body %s", resp.StatusCode, resp.Body)
	}
	if n := countUsers(t, s.Pool, "someone@gmail.com"); n != 0 {
		t.Fatalf("%d users created while closed", n)
	}

	s.LoginAs(t, "admin@example.com")
	patch(t, s, map[string]any{"roundChulaOpen": true})
	startSignup(t, s, "someone@gmail.com")
	resp = s.Do(t, http.MethodPost, "/api/v1/signup", gmailForm())
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("external and chula open: status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestOpenAPI_ListsSettings(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	resp := s.Do(t, http.MethodGet, "/openapi.json", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var doc struct {
		Paths map[string]map[string]struct {
			Responses map[string]any `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(resp.Body, &doc); err != nil {
		t.Fatalf("decode openapi: %v", err)
	}
	if _, ok := doc.Paths["/api/v1/settings"]["get"]; !ok {
		t.Errorf("GET /api/v1/settings missing")
	}
	patchOp, ok := doc.Paths["/api/v1/admin/settings"]["patch"]
	if !ok {
		t.Fatalf("PATCH /api/v1/admin/settings missing")
	}
	for _, status := range []string{"401", "403", "422"} {
		if _, ok := patchOp.Responses[status]; !ok {
			t.Errorf("PATCH has no %s response", status)
		}
	}
}

func decodeData(t *testing.T, resp *apptest.Response) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(resp.Body, &body); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	delete(body, "$schema")
	return body
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func dbToggles(t *testing.T, pool *pgxpool.Pool) toggles {
	t.Helper()
	var g toggles
	err := pool.QueryRow(context.Background(), `
SELECT round_eng_open, round_chula_open, round_external_open, group_rank_page_open, reward_page_open
FROM site_settings WHERE id = 1`).Scan(&g.RoundEngOpen, &g.RoundChulaOpen, &g.RoundExternalOpen, &g.GroupRankPageOpen, &g.RewardPageOpen)
	if err != nil {
		t.Fatalf("read site_settings: %v", err)
	}
	return g
}

func dbUpdatedAt(t *testing.T, pool *pgxpool.Pool) time.Time {
	t.Helper()
	var at time.Time
	if err := pool.QueryRow(context.Background(), "SELECT updated_at FROM site_settings WHERE id = 1").Scan(&at); err != nil {
		t.Fatalf("read updated_at: %v", err)
	}
	return at
}

func signIn(t *testing.T, s *apptest.Server, role string) {
	t.Helper()
	email := role + "@example.com"
	s.SeedUser(t, email)
	if _, err := s.Pool.Exec(context.Background(), "UPDATE users SET role = $1::role WHERE email = $2", role, email); err != nil {
		t.Fatalf("set role %s: %v", role, err)
	}
	s.LoginAs(t, email)
}

func setDB(t *testing.T, pool *pgxpool.Pool, set string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "UPDATE site_settings SET "+set+" WHERE id = 1"); err != nil {
		t.Fatalf("update site_settings: %v", err)
	}
}

func publicToggles(t *testing.T, s *apptest.Server) toggles {
	t.Helper()
	resp := s.Do(t, http.MethodGet, "/api/v1/settings", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("public settings: status %d, body %s", resp.StatusCode, resp.Body)
	}
	var g toggles
	if err := json.Unmarshal(resp.Body, &g); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	return g
}

func patch(t *testing.T, s *apptest.Server, body map[string]any) {
	t.Helper()
	resp := s.Do(t, http.MethodPatch, "/api/v1/admin/settings", body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch %v: status %d, body %s", body, resp.StatusCode, resp.Body)
	}
}

func startSignup(t *testing.T, s *apptest.Server, email string) {
	t.Helper()
	resp := s.GoogleLogin(t, auth.Claims{Email: email, EmailVerified: true})
	if resp.Header.Get("Location") != apptest.FrontendURL+"/register" {
		t.Fatalf("google login redirected to %q, want the sign-up page", resp.Header.Get("Location"))
	}
}

func gmailForm() map[string]any {
	return map[string]any{
		"firstName": "Somchai", "lastName": "Jaidee", "phone": "0812345678", "gender": "male",
		"userType": "other", "userTypeOther": "Parent", "pdpaConsent": true,
	}
}

func countUsers(t *testing.T, pool *pgxpool.Pool, email string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM users WHERE email = $1", email).Scan(&n); err != nil {
		t.Fatalf("count users: %v", err)
	}
	return n
}
