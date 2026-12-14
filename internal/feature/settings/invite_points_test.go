package settings_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
)

func TestSettings_InvitePointsDefaults(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	if got := publicRates(t, s); got != defaultRates {
		t.Errorf("public invitePoints %+v, want %+v", got, defaultRates)
	}
	signIn(t, s, "admin")
	if got := ratesOf(t, adminGet(t, s)); got != defaultRates {
		t.Errorf("admin invitePoints %+v, want %+v", got, defaultRates)
	}
}

func TestAdminSettings_PatchOneInvitePoint(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	setDB(t, s.Pool, "reward_page_open = true")

	resp := s.Do(t, http.MethodPatch, "/api/v1/admin/settings", map[string]any{"invitePoints": map[string]any{"otherInviter": 3}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	want := rates{EngInviter: 2, EngInvitee: 2, OtherInviter: 3, OtherInvitee: 1}
	if got := ratesOf(t, resp); got != want {
		t.Errorf("response %+v, want %+v", got, want)
	}
	if got := dbRates(t, s.Pool); got != want {
		t.Errorf("db %+v, want %+v", got, want)
	}
	if got := publicView(t, s); got != (view{RegistrationPhase: "closed", RewardPageOpen: true}) {
		t.Errorf("toggles changed: %+v", got)
	}
}

func TestAdminSettings_PatchAllInvitePointsWithToggle(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")

	resp := s.Do(t, http.MethodPatch, "/api/v1/admin/settings", map[string]any{
		"groupRankPageOpen": true,
		"invitePoints":      map[string]any{"engInviter": 10, "engInvitee": 8, "otherInviter": 4, "otherInvitee": 3},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	want := rates{EngInviter: 10, EngInvitee: 8, OtherInviter: 4, OtherInvitee: 3}
	if got := ratesOf(t, resp); got != want {
		t.Errorf("response %+v, want %+v", got, want)
	}
	if got := publicRates(t, s); got != want {
		t.Errorf("public %+v, want %+v", got, want)
	}
	if got := publicView(t, s); !got.GroupRankPageOpen {
		t.Errorf("groupRankPageOpen not changed: %+v", got)
	}
}

func TestAdminSettings_PatchInvitePointsNullKeepsValues(t *testing.T) {
	t.Parallel()
	start := rates{EngInviter: 7, EngInvitee: 6, OtherInviter: 5, OtherInvitee: 4}
	cases := map[string]struct {
		body map[string]any
		want rates
	}{
		"left out":         {map[string]any{"rewardPageOpen": true}, start},
		"null":             {map[string]any{"invitePoints": nil}, start},
		"empty object":     {map[string]any{"invitePoints": map[string]any{}}, start},
		"all keys null":    {map[string]any{"invitePoints": map[string]any{"engInviter": nil, "engInvitee": nil, "otherInviter": nil, "otherInvitee": nil}}, start},
		"null with change": {map[string]any{"invitePoints": map[string]any{"engInviter": nil, "otherInvitee": 9}}, rates{EngInviter: 7, EngInvitee: 6, OtherInviter: 5, OtherInvitee: 9}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, "admin")
			setDB(t, s.Pool, "eng_inviter_points = 7, eng_invitee_points = 6, other_inviter_points = 5, other_invitee_points = 4")

			if got := patchRates(t, s, tc.body); got != tc.want {
				t.Errorf("response %+v, want %+v", got, tc.want)
			}
			if got := dbRates(t, s.Pool); got != tc.want {
				t.Errorf("db %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestAdminSettings_PatchInvitePointsLimits(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")

	want := rates{EngInviter: 0, EngInvitee: 2147483647, OtherInviter: 0, OtherInvitee: 1}
	got := patchRates(t, s, map[string]any{"invitePoints": map[string]any{"engInviter": 0, "engInvitee": 2147483647, "otherInviter": 0}})
	if got != want {
		t.Errorf("response %+v, want %+v", got, want)
	}
	if got := dbRates(t, s.Pool); got != want {
		t.Errorf("db %+v, want %+v", got, want)
	}
}

func TestAdminSettings_InvitePointsApplyToNextInvite(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	patch(t, s, map[string]any{"registrationPhase": "all"})
	inviterID := s.SeedUser(t, "inviter@example.com")
	code := inviteCode(t, s.Pool, inviterID)

	first := signUpWithCode(t, s, "first@gmail.com", code)

	s.LoginAs(t, "admin@example.com")
	patchRates(t, s, map[string]any{"invitePoints": map[string]any{"otherInviter": 0, "otherInvitee": 5}})
	second := signUpWithCode(t, s, "second@gmail.com", code)

	want := map[ledgerKey]int32{
		{inviterID, "inviter", first}:  1,
		{first, "invitee", inviterID}:  1,
		{second, "invitee", inviterID}: 5,
	}
	got := ledger(t, s.Pool)
	if len(got) != len(want) {
		t.Errorf("ledger %v, want %v", got, want)
	}
	for k, amount := range want {
		if got[k] != amount {
			t.Errorf("ledger %+v = %d, want %d (all rows %v)", k, got[k], amount, got)
		}
	}
}

type ledgerKey struct {
	userID uuid.UUID
	source string
	refID  uuid.UUID
}

func signUpWithCode(t *testing.T, s *apptest.Server, email, code string) uuid.UUID {
	t.Helper()
	startSignup(t, s, email)
	form := gmailForm()
	form["inviterCode"] = code
	resp := s.Do(t, http.MethodPost, "/api/v1/signup", form)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("signup %s: status %d, body %s", email, resp.StatusCode, resp.Body)
	}
	var id uuid.UUID
	if err := s.Pool.QueryRow(context.Background(), "SELECT id FROM users WHERE email = $1", email).Scan(&id); err != nil {
		t.Fatalf("read user %s: %v", email, err)
	}
	return id
}

func inviteCode(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) string {
	t.Helper()
	var code string
	if err := pool.QueryRow(context.Background(), "SELECT invite_code FROM users WHERE id = $1", userID).Scan(&code); err != nil {
		t.Fatalf("read invite code: %v", err)
	}
	return code
}

func ledger(t *testing.T, pool *pgxpool.Pool) map[ledgerKey]int32 {
	t.Helper()
	rows, err := pool.Query(context.Background(), "SELECT user_id, source::text, ref_id, amount FROM point_transactions")
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	defer rows.Close()
	got := map[ledgerKey]int32{}
	for rows.Next() {
		var k ledgerKey
		var amount int32
		if err := rows.Scan(&k.userID, &k.source, &k.refID, &amount); err != nil {
			t.Fatalf("scan ledger: %v", err)
		}
		got[k] = amount
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	return got
}
