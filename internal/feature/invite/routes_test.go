package invite_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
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
		status, body := get(t, s, "/api/v1/invite/"+code)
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

	status, body := get(t, s, "/api/v1/invite/ZZZZZZ")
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
		status, body := get(t, s, "/api/v1/invite/"+code)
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
	resp := s.Do(t, http.MethodGet, "/api/v1/me/invite", nil)
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestSummaryRoute_NewUser(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	meID := s.SeedUser(t, meEmail)
	s.LoginAs(t, meEmail)

	resp := s.Do(t, http.MethodGet, "/api/v1/me/invite", nil)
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

	resp := s.Do(t, http.MethodGet, "/api/v1/me/invite", nil)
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

	resp := s.Do(t, http.MethodGet, "/api/v1/me/invite", nil)
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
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
