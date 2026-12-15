package points_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
)

type summary struct {
	Total        int64 `json:"total"`
	Invite       int64 `json:"invite"`
	Invitee      int64 `json:"invitee"`
	Redeem       int64 `json:"redeem"`
	Activity     int64 `json:"activity"`
	InvitedCount int64 `json:"invitedCount"`
}

const meEmail = "me@example.com"

func TestPoints_NotSignedIn(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	resp := s.Do(t, http.MethodGet, "/api/v1/me/points", nil)
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestPoints_NewUser(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	s.SeedUser(t, meEmail)
	s.LoginAs(t, meEmail)

	if got := getSummary(t, s); got != (summary{}) {
		t.Errorf("summary = %+v, want all zero", got)
	}
}

func TestPoints_EverySource(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	meID := s.SeedUser(t, meEmail)
	other := s.SeedUser(t, "other@example.com")
	for i := range 4 {
		friend := s.SeedUser(t, fmt.Sprintf("friend%d@example.com", i))
		exec(t, s, `UPDATE users SET invited_by = $1 WHERE id = $2`, meID, friend)
	}
	exec(t, s, `UPDATE users SET invited_by = $1 WHERE id = $2`, other, meID)
	for _, tx := range []struct {
		amount int
		source string
	}{
		{2, "inviter"}, {2, "inviter"}, {4, "inviter"},
		{1, "invitee"},
		{5, "redeem"},
		{1, "scan"}, {2, "scan"},
		{-6, "redemption"},
		{3, "admin"},
	} {
		exec(t, s, `INSERT INTO point_transactions (user_id, amount, source, reason) VALUES ($1, $2, $3, 'test')`, meID, tx.amount, tx.source)
	}
	exec(t, s, `INSERT INTO point_transactions (user_id, amount, source) VALUES ($1, 9, 'scan')`, other)
	s.LoginAs(t, meEmail)

	got := getSummary(t, s)
	want := summary{Total: 14, Invite: 8, Invitee: 1, Redeem: 5, Activity: 3, InvitedCount: 4}
	if got != want {
		t.Errorf("summary = %+v, want %+v", got, want)
	}
}

func TestPoints_DeletedUser(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	meID := s.SeedUser(t, meEmail)
	s.LoginAs(t, meEmail)
	exec(t, s, `DELETE FROM users WHERE id = $1`, meID)

	resp := s.Do(t, http.MethodGet, "/api/v1/me/points", nil)
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func getSummary(t *testing.T, s *apptest.Server) summary {
	t.Helper()
	resp := s.Do(t, http.MethodGet, "/api/v1/me/points", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	var got summary
	if err := json.Unmarshal(resp.Body, &got); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	return got
}

func exec(t *testing.T, s *apptest.Server, sql string, args ...any) {
	t.Helper()
	if _, err := s.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

