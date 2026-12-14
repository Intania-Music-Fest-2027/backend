package settings_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
)

type view struct {
	RegistrationPhase string `json:"registrationPhase"`
	GroupRankPageOpen bool   `json:"groupRankPageOpen"`
	RewardPageOpen    bool   `json:"rewardPageOpen"`
}

type rates struct {
	EngInviter   int32 `json:"engInviter"`
	EngInvitee   int32 `json:"engInvitee"`
	OtherInviter int32 `json:"otherInviter"`
	OtherInvitee int32 `json:"otherInvitee"`
}

type roundColumns struct {
	Eng, Chula, External bool
}

var (
	closedView   = view{RegistrationPhase: "closed"}
	viewKeys     = []string{"groupRankPageOpen", "invitePoints", "registrationPhase", "rewardPageOpen"}
	defaultRates = rates{EngInviter: 2, EngInvitee: 2, OtherInviter: 1, OtherInvitee: 1}
	phases       = []struct {
		name string
		cols roundColumns
	}{
		{"closed", roundColumns{}},
		{"eng", roundColumns{Eng: true}},
		{"chula", roundColumns{Eng: true, Chula: true}},
		{"all", roundColumns{Eng: true, Chula: true, External: true}},
	}
)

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
	if keys := sortedKeys(body); !slices.Equal(keys, viewKeys) {
		t.Errorf("keys %v, want %v", keys, viewKeys)
	}
	if got := publicView(t, s); got != closedView {
		t.Errorf("defaults %+v, want %+v", got, closedView)
	}
}

func TestSettings_PublicPhaseFollowsSignUpRules(t *testing.T) {
	t.Parallel()
	tests := []struct {
		cols roundColumns
		want string
	}{
		{roundColumns{}, "closed"},
		{roundColumns{Eng: true}, "eng"},
		{roundColumns{Chula: true}, "chula"},
		{roundColumns{Eng: true, Chula: true}, "chula"},
		{roundColumns{Chula: true, External: true}, "all"},
		{roundColumns{Eng: true, Chula: true, External: true}, "all"},
		{roundColumns{External: true}, "closed"},
		{roundColumns{Eng: true, External: true}, "eng"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			setRounds(t, s.Pool, tt.cols)
			if got := publicView(t, s).RegistrationPhase; got != tt.want {
				t.Errorf("columns %+v: registrationPhase %q, want %q", tt.cols, got, tt.want)
			}
		})
	}
}

func TestAdminSettings_SignedOut(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	requests := map[string]any{http.MethodGet: nil, http.MethodPatch: map[string]any{"registrationPhase": "all"}}
	for method, body := range requests {
		resp := s.Do(t, method, "/api/v1/admin/settings", body)
		if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
			t.Errorf("%s: status %d, body %s", method, resp.StatusCode, resp.Body)
		}
	}
	assertUnchanged(t, s.Pool)
}

func TestAdminSettings_NotAdmin(t *testing.T) {
	t.Parallel()
	for _, role := range []string{"user", "staff"} {
		t.Run(role, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, role)
			requests := map[string]any{http.MethodGet: nil, http.MethodPatch: map[string]any{"registrationPhase": "all"}}
			for method, body := range requests {
				resp := s.Do(t, method, "/api/v1/admin/settings", body)
				if resp.StatusCode != http.StatusForbidden || resp.Code(t) != "FORBIDDEN" {
					t.Errorf("%s: status %d, body %s", method, resp.StatusCode, resp.Body)
				}
			}
			assertUnchanged(t, s.Pool)
		})
	}
}

func TestAdminSettings_PatchInvalidBody(t *testing.T) {
	t.Parallel()
	cases := map[string]map[string]any{
		"unknown field":             {"scanOpen": true},
		"unknown and known fields":  {"registrationPhase": "eng", "scanOpen": true},
		"old round field":           {"roundEngOpen": true},
		"old state field":           {"registrationState": "eng"},
		"unknown phase":             {"registrationPhase": "external"},
		"phase with other case":     {"registrationPhase": "Eng"},
		"phase not a string":        {"registrationPhase": true},
		"page toggle not a boolean": {"groupRankPageOpen": "yes"},
		"negative invite points":    {"invitePoints": map[string]any{"engInvitee": -1}},
		"invite points over int32":  {"invitePoints": map[string]any{"otherInviter": 2147483648}},
		"invite points a fraction":  {"invitePoints": map[string]any{"engInviter": 1.5}},
		"invite points a string":    {"invitePoints": map[string]any{"engInviter": "3"}},
		"invite points not object":  {"invitePoints": 3},
		"unknown invite points key": {"invitePoints": map[string]any{"inviter": 3}},
		"bad points with a change":  {"rewardPageOpen": true, "invitePoints": map[string]any{"engInviter": 5, "engInvitee": -1}},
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
			assertUnchanged(t, s.Pool)
		})
	}
}

func TestAdminSettings_PatchEachPhase(t *testing.T) {
	t.Parallel()
	for _, st := range phases {
		t.Run(st.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, "admin")
			start := roundColumns{Eng: true, Chula: true, External: true}
			if st.name == "all" {
				start = roundColumns{}
			}
			setRounds(t, s.Pool, start)
			want := view{RegistrationPhase: st.name}

			if got := patch(t, s, map[string]any{"registrationPhase": st.name}); got != want {
				t.Errorf("response %+v, want %+v", got, want)
			}
			if got := dbRounds(t, s.Pool); got != st.cols {
				t.Errorf("db round columns %+v, want %+v", got, st.cols)
			}
			if got := publicView(t, s); got != want {
				t.Errorf("public %+v, want %+v", got, want)
			}
			if got := decodeData(t, adminGet(t, s))["registrationPhase"]; got != st.name {
				t.Errorf("admin registrationPhase %v, want %q", got, st.name)
			}
		})
	}
}

func TestAdminSettings_PatchEachPage(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"groupRankPageOpen", "rewardPageOpen"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, "admin")
			setRounds(t, s.Pool, roundColumns{Eng: true})
			want := view{RegistrationPhase: "eng"}
			if err := json.Unmarshal([]byte(`{"`+key+`":true}`), &want); err != nil {
				t.Fatal(err)
			}

			if got := patch(t, s, map[string]any{key: true}); got != want {
				t.Errorf("response %+v, want %+v", got, want)
			}
			if got := publicView(t, s); got != want {
				t.Errorf("public %+v, want %+v", got, want)
			}
			if got := dbRounds(t, s.Pool); got != (roundColumns{Eng: true}) {
				t.Errorf("round columns changed to %+v", got)
			}
		})
	}
}

func TestAdminSettings_PatchUpdatesOnlySentFields(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	setDB(t, s.Pool, "reward_page_open = true, scan_open = true")
	before := dbUpdatedAt(t, s.Pool)

	resp := s.Do(t, http.MethodPatch, "/api/v1/admin/settings", map[string]any{"registrationPhase": "chula", "groupRankPageOpen": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if keys := sortedKeys(decodeData(t, resp)); !slices.Equal(keys, viewKeys) {
		t.Errorf("keys %v, want %v", keys, viewKeys)
	}
	var got view
	if err := json.Unmarshal(resp.Body, &got); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	want := view{RegistrationPhase: "chula", GroupRankPageOpen: true, RewardPageOpen: true}
	if got != want {
		t.Errorf("response %+v, want %+v", got, want)
	}
	if after := dbUpdatedAt(t, s.Pool); !after.After(before) {
		t.Errorf("updated_at %v, want later than %v", after, before)
	}
	if got := publicView(t, s); got != want {
		t.Errorf("public %+v, want %+v", got, want)
	}
	var scanOpen bool
	if err := s.Pool.QueryRow(context.Background(), "SELECT scan_open FROM site_settings WHERE id = 1").Scan(&scanOpen); err != nil || !scanOpen {
		t.Errorf("scan_open %v (%v), want it left true", scanOpen, err)
	}
}

func TestAdminSettings_PatchNullKeepsCurrentValues(t *testing.T) {
	t.Parallel()
	cases := map[string]map[string]any{
		"empty":              {},
		"all null":           {"registrationPhase": nil, "groupRankPageOpen": nil, "rewardPageOpen": nil},
		"phase null":         {"registrationPhase": nil},
		"page toggle null":   {"rewardPageOpen": nil},
		"null with a change": {"registrationPhase": nil, "groupRankPageOpen": false},
	}
	want := view{RegistrationPhase: "chula", RewardPageOpen: true}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, "admin")
			setRounds(t, s.Pool, roundColumns{Eng: true, Chula: true})
			setDB(t, s.Pool, "reward_page_open = true")

			if got := patch(t, s, body); got != want {
				t.Errorf("response %+v, want %+v", got, want)
			}
			if got := dbRounds(t, s.Pool); got != (roundColumns{Eng: true, Chula: true}) {
				t.Errorf("db round columns %+v, want eng and chula", got)
			}
			if got := publicView(t, s); got != want {
				t.Errorf("public %+v, want %+v", got, want)
			}
		})
	}
}

func TestAdminSettings_PatchSameValue(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	setRounds(t, s.Pool, roundColumns{Eng: true})
	before := dbUpdatedAt(t, s.Pool)

	patch(t, s, map[string]any{"registrationPhase": "eng"})
	if got := dbRounds(t, s.Pool); got != (roundColumns{Eng: true}) {
		t.Errorf("db round columns %+v, want eng only", got)
	}
	if after := dbUpdatedAt(t, s.Pool); !after.After(before) {
		t.Errorf("updated_at %v, want later than %v", after, before)
	}
}

func TestAdminSettings_PhaseControlsSignUp(t *testing.T) {
	t.Parallel()
	accounts := []struct {
		name   string
		claims auth.Claims
	}{
		{"eng student", auth.Claims{Email: "6930012321@student.chula.ac.th", EmailVerified: true, HostedDomain: "student.chula.ac.th"}},
		{"other chula student", auth.Claims{Email: "6530012322@student.chula.ac.th", EmailVerified: true, HostedDomain: "student.chula.ac.th"}},
		{"gmail", auth.Claims{Email: "someone@gmail.com", EmailVerified: true}},
	}
	canSignUp := map[string][]bool{
		"closed": {false, false, false},
		"eng":    {true, false, false},
		"chula":  {true, true, false},
		"all":    {true, true, true},
	}
	for _, st := range phases {
		t.Run(st.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, "admin")
			patch(t, s, map[string]any{"registrationPhase": st.name})
			for i, a := range accounts {
				want := apptest.FrontendURL + "/login?error=REGISTRATION_CLOSED"
				if canSignUp[st.name][i] {
					want = apptest.FrontendURL + "/register"
				}
				if loc := s.GoogleLogin(t, a.claims).Header.Get("Location"); loc != want {
					t.Errorf("%s: google login redirected to %q, want %q", a.name, loc, want)
				}
			}
		})
	}
}

func TestAdminSettings_GroupRankOpensInEveryOpenPhase(t *testing.T) {
	t.Parallel()
	for _, st := range phases {
		t.Run(st.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, "admin")
			patch(t, s, map[string]any{"registrationPhase": st.name, "groupRankPageOpen": true})
			resp := s.Do(t, http.MethodGet, "/api/v1/rank/groups", nil)
			if st.name == "closed" {
				if resp.StatusCode != http.StatusForbidden || resp.Code(t) != "RANK_CLOSED" {
					t.Errorf("status %d, body %s, want 403 RANK_CLOSED", resp.StatusCode, resp.Body)
				}
				return
			}
			if resp.StatusCode != http.StatusOK {
				t.Errorf("status %d, body %s, want 200", resp.StatusCode, resp.Body)
			}
		})
	}
}

func TestAdminSettings_PatchAppliesToSignUpRightAway(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	patch(t, s, map[string]any{"registrationPhase": "chula"})
	resp := s.GoogleLogin(t, auth.Claims{Email: "someone@gmail.com", EmailVerified: true})
	if loc := resp.Header.Get("Location"); loc != apptest.FrontendURL+"/login?error=REGISTRATION_CLOSED" {
		t.Fatalf("chula phase: google login redirected to %q", loc)
	}

	s.LoginAs(t, "admin@example.com")
	patch(t, s, map[string]any{"registrationPhase": "all"})
	startSignup(t, s, "someone@gmail.com")
	resp = s.Do(t, http.MethodPost, "/api/v1/signup", gmailForm())
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("all phase: status %d, body %s", resp.StatusCode, resp.Body)
	}
	if n := countUsers(t, s.Pool, "someone@gmail.com"); n != 1 {
		t.Errorf("%d users, want 1", n)
	}
}

func TestAdminSettings_GetMatchesPublic(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	setDB(t, s.Pool, "round_eng_open = true, round_chula_open = true, group_rank_page_open = true, scan_open = true, registration_target = 5000")

	resp := adminGet(t, s)
	if keys := sortedKeys(decodeData(t, resp)); !slices.Equal(keys, viewKeys) {
		t.Errorf("keys %v, want %v", keys, viewKeys)
	}
	var got view
	if err := json.Unmarshal(resp.Body, &got); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	want := view{RegistrationPhase: "chula", GroupRankPageOpen: true}
	if got != want {
		t.Errorf("admin %+v, want %+v", got, want)
	}
	if pub := publicView(t, s); pub != got {
		t.Errorf("public %+v, admin %+v, want the same", pub, got)
	}
	setDB(t, s.Pool, "eng_inviter_points = 7, eng_invitee_points = 6, other_inviter_points = 5, other_invitee_points = 0")
	wantRates := rates{EngInviter: 7, EngInvitee: 6, OtherInviter: 5}
	if got := ratesOf(t, adminGet(t, s)); got != wantRates {
		t.Errorf("admin invitePoints %+v, want %+v", got, wantRates)
	}
	if got := publicRates(t, s); got != wantRates {
		t.Errorf("public invitePoints %+v, want %+v", got, wantRates)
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
	if !strings.Contains(string(resp.Body), `"enum":["closed","eng","chula","all"]`) {
		t.Errorf("openapi does not list the registrationPhase values")
	}
	for _, key := range []string{`"invitePoints"`, `"engInviter"`, `"otherInvitee"`} {
		if !strings.Contains(string(resp.Body), key) {
			t.Errorf("openapi does not list %s", key)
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

func dbRounds(t *testing.T, pool *pgxpool.Pool) roundColumns {
	t.Helper()
	var c roundColumns
	err := pool.QueryRow(context.Background(),
		"SELECT round_eng_open, round_chula_open, round_external_open FROM site_settings WHERE id = 1").
		Scan(&c.Eng, &c.Chula, &c.External)
	if err != nil {
		t.Fatalf("read round columns: %v", err)
	}
	return c
}

func assertUnchanged(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	var changed bool
	err := pool.QueryRow(context.Background(), `
SELECT round_eng_open OR round_chula_open OR round_external_open OR group_rank_page_open OR reward_page_open OR scan_open
    OR (eng_inviter_points, eng_invitee_points, other_inviter_points, other_invitee_points) <> (2, 2, 1, 1)
FROM site_settings WHERE id = 1`).Scan(&changed)
	if err != nil {
		t.Fatalf("read site_settings: %v", err)
	}
	if changed {
		t.Error("settings changed")
	}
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

func setRounds(t *testing.T, pool *pgxpool.Pool, c roundColumns) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		"UPDATE site_settings SET round_eng_open = $1, round_chula_open = $2, round_external_open = $3 WHERE id = 1",
		c.Eng, c.Chula, c.External)
	if err != nil {
		t.Fatalf("set round columns: %v", err)
	}
}

func publicView(t *testing.T, s *apptest.Server) view {
	t.Helper()
	resp := s.Do(t, http.MethodGet, "/api/v1/settings", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("public settings: status %d, body %s", resp.StatusCode, resp.Body)
	}
	var v view
	if err := json.Unmarshal(resp.Body, &v); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	return v
}

func adminGet(t *testing.T, s *apptest.Server) *apptest.Response {
	t.Helper()
	resp := s.Do(t, http.MethodGet, "/api/v1/admin/settings", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin settings: status %d, body %s", resp.StatusCode, resp.Body)
	}
	return resp
}

func patch(t *testing.T, s *apptest.Server, body map[string]any) view {
	t.Helper()
	resp := s.Do(t, http.MethodPatch, "/api/v1/admin/settings", body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch %v: status %d, body %s", body, resp.StatusCode, resp.Body)
	}
	var v view
	if err := json.Unmarshal(resp.Body, &v); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	return v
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

func ratesOf(t *testing.T, resp *apptest.Response) rates {
	t.Helper()
	var body struct {
		InvitePoints *rates `json:"invitePoints"`
	}
	if err := json.Unmarshal(resp.Body, &body); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	if body.InvitePoints == nil {
		t.Fatalf("no invitePoints in %s", resp.Body)
	}
	return *body.InvitePoints
}

func publicRates(t *testing.T, s *apptest.Server) rates {
	t.Helper()
	resp := s.Do(t, http.MethodGet, "/api/v1/settings", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("public settings: status %d, body %s", resp.StatusCode, resp.Body)
	}
	return ratesOf(t, resp)
}

func patchRates(t *testing.T, s *apptest.Server, body map[string]any) rates {
	t.Helper()
	resp := s.Do(t, http.MethodPatch, "/api/v1/admin/settings", body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch %v: status %d, body %s", body, resp.StatusCode, resp.Body)
	}
	return ratesOf(t, resp)
}

func dbRates(t *testing.T, pool *pgxpool.Pool) rates {
	t.Helper()
	var r rates
	err := pool.QueryRow(context.Background(),
		"SELECT eng_inviter_points, eng_invitee_points, other_inviter_points, other_invitee_points FROM site_settings WHERE id = 1").
		Scan(&r.EngInviter, &r.EngInvitee, &r.OtherInviter, &r.OtherInvitee)
	if err != nil {
		t.Fatalf("read invite points: %v", err)
	}
	return r
}
