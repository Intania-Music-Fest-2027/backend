package invite_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/invite"
)

func TestPreview_KnownCode(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	inviter := insertUser(t, s.Pool, 1, true)

	for _, code := range []string{inviter.Code, strings.ToLower(inviter.Code)} {
		status, body := get(t, s, "/v1/invite/"+code)
		if status != http.StatusOK {
			t.Fatalf("%s: status %d, body %s", code, status, body)
		}
		var got map[string]any
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		if got["valid"] != true || got["inviterNickname"] != "nick1" {
			t.Errorf("%s: body = %s, want valid with nick1", code, body)
		}
	}
}

func TestPreview_UnknownCodeIsStillOK(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)

	status, body := get(t, s, "/v1/invite/ZZZZZZ")
	if status != http.StatusOK {
		t.Fatalf("status %d, body %s", status, body)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if _, has := got["inviterNickname"]; has || got["valid"] != false {
		t.Errorf("body = %s, want valid=false and no inviterNickname", body)
	}
}

func TestPreview_BadFormat(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)

	for _, code := range []string{"ABCDE", "ABCDEFG", "AB-12C"} {
		status, body := get(t, s, "/v1/invite/"+code)
		if status != http.StatusUnprocessableEntity || !strings.Contains(string(body), `"VALIDATION_FAILED"`) {
			t.Errorf("%s: status %d, body %s; want 422 VALIDATION_FAILED", code, status, body)
		}
	}
}

type summaryBody struct {
	InviteCode      string  `json:"inviteCode"`
	InviteLink      string  `json:"inviteLink"`
	InvitedCount    int64   `json:"invitedCount"`
	InvitePoints    int64   `json:"invitePoints"`
	Invited         bool    `json:"invited"`
	InviterNickname *string `json:"inviterNickname"`
}

const meEmail = "me@example.com"

func TestSummaryRoute_NotSignedIn(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	resp := s.Do(t, http.MethodGet, "/v1/me/invite", nil)
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestSummaryRoute_NewUser(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	meID := s.SeedUser(t, meEmail)
	s.LoginAs(t, meEmail)

	resp := s.Do(t, http.MethodGet, "/v1/me/invite", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	var raw map[string]any
	if err := json.Unmarshal(resp.Body, &raw); err != nil {
		t.Fatal(err)
	}
	if _, has := raw["inviterNickname"]; has {
		t.Errorf("body = %s, want no inviterNickname", resp.Body)
	}
	got := decodeSummary(t, resp.Body)
	code := inviteCodeOf(t, s, meID)
	if got.InviteCode != code || !strings.HasSuffix(got.InviteLink, "/web/register?ref="+code) {
		t.Errorf("code/link = %q %q, want %q", got.InviteCode, got.InviteLink, code)
	}
	if got.Invited || got.InvitedCount != 0 || got.InvitePoints != 0 {
		t.Errorf("summary = %+v, want not invited, 0 friends and 0 invite points", got)
	}
}

func TestSummaryRoute_InvitedWithFriends(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	svc := invite.NewService(s.Pool, frontendURL)
	meID := s.SeedUser(t, meEmail)
	inviter := insertUser(t, s.Pool, 1, true)
	friendA := insertUser(t, s.Pool, 2, false)
	friendB := insertUser(t, s.Pool, 3, false)
	code := inviteCodeOf(t, s, meID)
	mustApply(t, svc, s.Pool, meID, inviter.Code)
	mustApply(t, svc, s.Pool, friendA.ID, code)
	mustApply(t, svc, s.Pool, friendB.ID, code)
	s.LoginAs(t, meEmail)

	resp := s.Do(t, http.MethodGet, "/v1/me/invite", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	got := decodeSummary(t, resp.Body)
	if !got.Invited || got.InviterNickname == nil || *got.InviterNickname != "nick1" {
		t.Errorf("invited by = %v %v, want nick1", got.Invited, got.InviterNickname)
	}
	if got.InvitedCount != 2 {
		t.Errorf("invitedCount = %d, want 2", got.InvitedCount)
	}
	var want int64
	if err := s.Pool.QueryRow(context.Background(),
		`SELECT COALESCE(sum(amount), 0) FROM point_transactions WHERE user_id = $1 AND source = 'inviter'`, meID).Scan(&want); err != nil {
		t.Fatal(err)
	}
	if want == 0 || got.InvitePoints != want {
		t.Errorf("invitePoints = %d, want %d from the 2 friends only", got.InvitePoints, want)
	}
}

func TestSummaryRoute_DeletedUser(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	meID := s.SeedUser(t, meEmail)
	s.LoginAs(t, meEmail)
	if _, err := s.Pool.Exec(context.Background(), "DELETE FROM users WHERE id = $1", meID); err != nil {
		t.Fatalf("delete user: %v", err)
	}

	resp := s.Do(t, http.MethodGet, "/v1/me/invite", nil)
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestApplyRoute_OK(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	meID := s.SeedUser(t, meEmail)
	inviter := insertUser(t, s.Pool, 1, true)
	setRates(t, s.Pool, "eng_inviter_points = 7, eng_invitee_points = 3")
	s.LoginAs(t, meEmail)

	resp := applyCode(t, s, map[string]any{"code": " " + strings.ToLower(inviter.Code) + " "})

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	var got map[string]any
	if err := json.Unmarshal(resp.Body, &got); err != nil {
		t.Fatal(err)
	}
	if got["points"] != float64(3) || got["inviterNickname"] != "nick1" {
		t.Errorf("body = %s, want points 3 and nick1", resp.Body)
	}
	if by := invitedBy(t, s.Pool, meID); by == nil || *by != inviter.ID {
		t.Errorf("invited_by = %v, want %s", by, inviter.ID)
	}
	wantPoints(t, s.Pool, []pointRow{
		{UserID: inviter.ID, Amount: 7, Source: "inviter", RefID: meID},
		{UserID: meID, Amount: 3, Source: "invitee", RefID: inviter.ID},
	})
}

func TestApplyRoute_NoNicknameAndZeroPoints(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	s.SeedUser(t, meEmail)
	inviterID := s.SeedUser(t, "inviter@example.com")
	setRates(t, s.Pool, "other_invitee_points = 0")
	s.LoginAs(t, meEmail)

	resp := applyCode(t, s, map[string]any{"code": inviteCodeOf(t, s, inviterID)})

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	var got map[string]any
	if err := json.Unmarshal(resp.Body, &got); err != nil {
		t.Fatal(err)
	}
	if _, has := got["inviterNickname"]; has || got["points"] != float64(0) {
		t.Errorf("body = %s, want points 0 and no inviterNickname", resp.Body)
	}
}

func TestApplyRoute_NotSignedIn(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)

	resp := applyCode(t, s, map[string]any{"code": "T00001"})

	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestApplyRoute_DeletedUser(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	meID := s.SeedUser(t, meEmail)
	inviter := insertUser(t, s.Pool, 1, false)
	s.LoginAs(t, meEmail)
	deleteUser(t, s, meID)

	resp := applyCode(t, s, map[string]any{"code": inviter.Code})

	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	wantPoints(t, s.Pool, nil)
}

func TestApplyRoute_Errors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		setup  func(t *testing.T, s *apptest.Server, meID uuid.UUID, inviter user)
		body   func(myCode string, inviter user) map[string]any
		status int
		code   string
	}{
		{
			name:   "malformed code",
			body:   func(string, user) map[string]any { return map[string]any{"code": "AB-12"} },
			status: http.StatusUnprocessableEntity,
			code:   "VALIDATION_FAILED",
		},
		{
			name:   "blank code",
			body:   func(string, user) map[string]any { return map[string]any{"code": "   "} },
			status: http.StatusUnprocessableEntity,
			code:   "VALIDATION_FAILED",
		},
		{
			name:   "missing code",
			body:   func(string, user) map[string]any { return map[string]any{} },
			status: http.StatusUnprocessableEntity,
			code:   "VALIDATION_FAILED",
		},
		{
			name:   "unknown code",
			body:   func(string, user) map[string]any { return map[string]any{"code": "ZZZZZZ"} },
			status: http.StatusNotFound,
			code:   "INVITE_NOT_FOUND",
		},
		{
			name:   "own code",
			body:   func(myCode string, _ user) map[string]any { return map[string]any{"code": myCode} },
			status: http.StatusBadRequest,
			code:   "SELF_INVITE",
		},
		{
			name: "already used a code",
			setup: func(t *testing.T, s *apptest.Server, meID uuid.UUID, _ user) {
				first := insertUser(t, s.Pool, 2, false)
				mustApply(t, invite.NewService(s.Pool, frontendURL), s.Pool, meID, first.Code)
			},
			body:   func(_ string, inviter user) map[string]any { return map[string]any{"code": inviter.Code} },
			status: http.StatusConflict,
			code:   "ALREADY_INVITED",
		},
		{
			name: "used a code that paid no points",
			setup: func(t *testing.T, s *apptest.Server, meID uuid.UUID, _ user) {
				setRates(t, s.Pool, "other_invitee_points = 0")
				first := insertUser(t, s.Pool, 2, false)
				mustApply(t, invite.NewService(s.Pool, frontendURL), s.Pool, meID, first.Code)
			},
			body:   func(string, user) map[string]any { return map[string]any{"code": "ZZZZZZ"} },
			status: http.StatusConflict,
			code:   "ALREADY_INVITED",
		},
		{
			name: "code used up",
			setup: func(t *testing.T, s *apptest.Server, _ uuid.UUID, inviter user) {
				seedInvitees(t, s.Pool, inviter.ID, invite.MaxInvitees)
			},
			body:   func(_ string, inviter user) map[string]any { return map[string]any{"code": inviter.Code} },
			status: http.StatusConflict,
			code:   "INVITE_LIMIT_REACHED",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			meID := s.SeedUser(t, meEmail)
			inviter := insertUser(t, s.Pool, 1, false)
			if c.setup != nil {
				c.setup(t, s, meID, inviter)
			}
			byBefore, pointsBefore := invitedBy(t, s.Pool, meID), countPoints(t, s.Pool)
			s.LoginAs(t, meEmail)

			resp := applyCode(t, s, c.body(inviteCodeOf(t, s, meID), inviter))

			if resp.StatusCode != c.status || resp.Code(t) != c.code {
				t.Errorf("status %d, body %s; want %d %s", resp.StatusCode, resp.Body, c.status, c.code)
			}
			if by := invitedBy(t, s.Pool, meID); !reflect.DeepEqual(by, byBefore) {
				t.Errorf("invited_by = %v, want %v", by, byBefore)
			}
			if n := countPoints(t, s.Pool); n != pointsBefore {
				t.Errorf("point rows = %d, want %d", n, pointsBefore)
			}
		})
	}
}

func TestApplyRoute_DeletedInviterStillCounts(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	a := insertUser(t, s.Pool, 1, false)
	meID := s.SeedUser(t, meEmail)
	c := insertUser(t, s.Pool, 2, false)
	s.LoginAs(t, meEmail)
	if resp := applyCode(t, s, map[string]any{"code": a.Code}); resp.StatusCode != http.StatusOK {
		t.Fatalf("first apply: status %d, body %s", resp.StatusCode, resp.Body)
	}
	deleteUser(t, s, a.ID)
	if by := invitedBy(t, s.Pool, meID); by != nil {
		t.Fatalf("invited_by = %v, want NULL after the inviter is deleted", by)
	}

	resp := applyCode(t, s, map[string]any{"code": c.Code})

	if resp.StatusCode != http.StatusConflict || resp.Code(t) != "ALREADY_INVITED" {
		t.Errorf("status %d, body %s; want 409 ALREADY_INVITED", resp.StatusCode, resp.Body)
	}
	if by := invitedBy(t, s.Pool, meID); by != nil {
		t.Errorf("invited_by = %v, want NULL", by)
	}
	wantPoints(t, s.Pool, []pointRow{
		{UserID: meID, Amount: 1, Source: "invitee", RefID: a.ID},
	})
}

func TestApplyRoute_ConcurrentCodesOnlyOneWins(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	s.SeedUser(t, meEmail)
	inviters := []user{insertUser(t, s.Pool, 1, false), insertUser(t, s.Pool, 2, false)}
	s.LoginAs(t, meEmail)

	var wg sync.WaitGroup
	resps := make([]*apptest.Response, len(inviters))
	for i, inviter := range inviters {
		wg.Go(func() {
			resps[i] = applyCode(t, s, map[string]any{"code": inviter.Code})
		})
	}
	wg.Wait()

	var statuses []int
	for _, resp := range resps {
		if resp == nil {
			t.Fatal("a request did not finish")
		}
		statuses = append(statuses, resp.StatusCode)
		if resp.StatusCode == http.StatusConflict && resp.Code(t) != "ALREADY_INVITED" {
			t.Errorf("body %s, want ALREADY_INVITED", resp.Body)
		}
	}
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{http.StatusOK, http.StatusConflict}) {
		t.Errorf("statuses = %v, want one 200 and one 409", statuses)
	}
	if n := countPoints(t, s.Pool); n != 2 {
		t.Errorf("point rows = %d, want 2", n)
	}
}

func decodeSummary(t *testing.T, body []byte) summaryBody {
	t.Helper()
	var got summaryBody
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return got
}

func inviteCodeOf(t *testing.T, s *apptest.Server, id uuid.UUID) string {
	t.Helper()
	var code string
	if err := s.Pool.QueryRow(context.Background(), `SELECT invite_code FROM users WHERE id = $1`, id).Scan(&code); err != nil {
		t.Fatal(err)
	}
	return code
}

func applyCode(t *testing.T, s *apptest.Server, body map[string]any) *apptest.Response {
	t.Helper()
	return s.Do(t, http.MethodPost, "/v1/me/invite", body)
}

func deleteUser(t *testing.T, s *apptest.Server, id uuid.UUID) {
	t.Helper()
	if _, err := s.Pool.Exec(context.Background(), "DELETE FROM users WHERE id = $1", id); err != nil {
		t.Fatalf("delete user: %v", err)
	}
}

func get(t *testing.T, s *apptest.Server, path string) (int, []byte) {
	t.Helper()
	resp, err := s.Client.Get(s.URL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, body
}
