package points_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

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

type transaction struct {
	ID        string  `json:"id"`
	Amount    int32   `json:"amount"`
	Source    string  `json:"source"`
	Reason    *string `json:"reason"`
	CreatedAt string  `json:"createdAt"`
}

const historyPath = "/api/v1/me/points/history"

func TestHistory_NotSignedIn(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	resp := s.Do(t, http.MethodGet, historyPath, nil)
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestHistory_NewUser(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	s.SeedUser(t, meEmail)
	s.LoginAs(t, meEmail)

	resp := s.Do(t, http.MethodGet, historyPath, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	var got struct {
		Transactions []transaction `json:"transactions"`
	}
	if err := json.Unmarshal(resp.Body, &got); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	if got.Transactions == nil || len(got.Transactions) != 0 {
		t.Errorf("transactions = %#v, want an empty array, not null", got.Transactions)
	}
}

func TestHistory_NewestFirstAndOnlyMine(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	meID := s.SeedUser(t, meEmail)
	other := s.SeedUser(t, "other@example.com")
	for _, tx := range []struct {
		amount int
		source string
		reason *string
		at     string
	}{
		{2, "inviter", nil, "2026-12-01T10:00:00Z"},
		{-6, "redemption", nil, "2026-12-03T10:00:00Z"},
		{3, "admin", new("stage bonus"), "2026-12-02T10:00:00Z"},
		{1, "scan", new("Booth A"), "2026-12-04T10:00:00Z"},
	} {
		exec(t, s, `INSERT INTO point_transactions (user_id, amount, source, reason, created_at) VALUES ($1, $2, $3, $4, $5)`, meID, tx.amount, tx.source, tx.reason, tx.at)
	}
	exec(t, s, `INSERT INTO point_transactions (user_id, amount, source) VALUES ($1, 9, 'scan')`, other)
	s.LoginAs(t, meEmail)

	got := getHistory(t, s)
	want := []struct {
		amount int32
		source string
		reason *string
		at     string
	}{
		{1, "scan", new("Booth A"), "2026-12-04T10:00:00Z"},
		{-6, "redemption", nil, "2026-12-03T10:00:00Z"},
		{3, "admin", new("stage bonus"), "2026-12-02T10:00:00Z"},
		{2, "inviter", nil, "2026-12-01T10:00:00Z"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d transactions, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		at, err := time.Parse(time.RFC3339, g.CreatedAt)
		if err != nil {
			t.Fatalf("transaction %d createdAt %q: %v", i, g.CreatedAt, err)
		}
		wantAt, err := time.Parse(time.RFC3339, w.at)
		if err != nil {
			t.Fatalf("want %d at %q: %v", i, w.at, err)
		}
		if g.Amount != w.amount || g.Source != w.source || !sameReason(g.Reason, w.reason) || !at.Equal(wantAt) || g.ID == "" {
			t.Errorf("transaction %d = %+v (reason %s), want %+v (reason %s)", i, g, show(g.Reason), w, show(w.reason))
		}
	}
}

func TestHistory_DeletedUser(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	meID := s.SeedUser(t, meEmail)
	s.LoginAs(t, meEmail)
	exec(t, s, `DELETE FROM users WHERE id = $1`, meID)

	resp := s.Do(t, http.MethodGet, historyPath, nil)
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func getHistory(t *testing.T, s *apptest.Server) []transaction {
	t.Helper()
	resp := s.Do(t, http.MethodGet, historyPath, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	var got struct {
		Transactions []transaction `json:"transactions"`
	}
	if err := json.Unmarshal(resp.Body, &got); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	return got.Transactions
}

func sameReason(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func show(r *string) string {
	if r == nil {
		return "null"
	}
	return fmt.Sprintf("%q", *r)
}
