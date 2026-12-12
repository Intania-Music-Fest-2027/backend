package settings_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/settings"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

func TestGet_SeesChangesRightAway(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	if got := publicView(t, s); got != closedView {
		t.Fatalf("public before change %+v", got)
	}
	setDB(t, s.Pool, "reward_page_open = true, round_eng_open = true")
	if got, want := publicView(t, s), (view{RegistrationState: "eng", RewardPageOpen: true}); got != want {
		t.Errorf("public after change %+v, want %+v", got, want)
	}
}

func TestRequire(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	svc := settings.NewService(s.Pool)
	setDB(t, s.Pool, "reward_page_open = true")

	if err := svc.Require(context.Background(), func(r db.SiteSetting) bool { return r.RewardPageOpen }); err != nil {
		t.Errorf("open: %v, want nil", err)
	}
	err := svc.Require(context.Background(), func(r db.SiteSetting) bool { return r.GroupRankPageOpen })
	var p *apierr.Problem
	if !errors.As(err, &p) || p.Code != apierr.CodeFeatureClosed || p.Status != http.StatusForbidden || p.Detail != settings.ClosedDetail {
		t.Errorf("closed: %v, want 403 FEATURE_CLOSED", err)
	}
}

func TestGet_MissingRow(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	if _, err := s.Pool.Exec(context.Background(), "DELETE FROM site_settings"); err != nil {
		t.Fatalf("delete site_settings: %v", err)
	}
	svc := settings.NewService(s.Pool)

	_, err := svc.Get(context.Background())
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("err %v, want a wrapped pgx.ErrNoRows", err)
	}
	var p *apierr.Problem
	if errors.As(err, &p) {
		t.Errorf("missing row returned client error %v, want a 500", p.Code)
	}
	if err := svc.Require(context.Background(), func(db.SiteSetting) bool { return true }); err == nil {
		t.Error("Require swallowed the missing row")
	}
	resp := s.Do(t, http.MethodGet, "/api/v1/settings", nil)
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("public settings status %d, want 500", resp.StatusCode)
	}
}

func TestAdminSettings_MissingRow(t *testing.T) {
	t.Parallel()
	requests := []struct {
		method string
		body   any
	}{
		{http.MethodGet, nil},
		{http.MethodPatch, map[string]any{"registrationState": "eng"}},
	}
	for _, tt := range requests {
		t.Run(tt.method, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, "admin")
			if _, err := s.Pool.Exec(context.Background(), "DELETE FROM site_settings"); err != nil {
				t.Fatalf("delete site_settings: %v", err)
			}
			resp := s.Do(t, tt.method, "/api/v1/admin/settings", tt.body)
			if resp.StatusCode != http.StatusInternalServerError || resp.Code(t) != "INTERNAL_ERROR" {
				t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
			}
			var n int
			if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM site_settings").Scan(&n); err != nil {
				t.Fatalf("count site_settings: %v", err)
			}
			if n != 0 {
				t.Errorf("%d site_settings rows, want the row to stay missing", n)
			}
		})
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func captureLogs(t *testing.T) *syncBuffer {
	t.Helper()
	logs := &syncBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return logs
}

func logEntries(t *testing.T, logs *syncBuffer, msg string) []map[string]any {
	t.Helper()
	var entries []map[string]any
	for line := range strings.Lines(logs.String()) {
		var e map[string]any
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if e["msg"] == msg {
			entries = append(entries, e)
		}
	}
	return entries
}

func TestUpdateToggles_Logs(t *testing.T) {
	logs := captureLogs(t)
	s := apptest.NewServer(t)
	adminID := s.SeedUser(t, "admin@example.com")
	svc := settings.NewService(s.Pool)
	eng, off := settings.RoundEng, false

	if _, err := svc.UpdateToggles(context.Background(), adminID, settings.Toggles{Round: &eng, RewardPageOpen: &off}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateToggles(context.Background(), adminID, settings.Toggles{Round: &eng}); err != nil {
		t.Fatal(err)
	}

	entries := logEntries(t, logs, "settings_updated")
	if len(entries) != 2 {
		t.Fatalf("%d settings_updated logs, want 2: %s", len(entries), logs)
	}
	first, second := entries[0], entries[1]
	if first["admin_id"] != adminID.String() || first["changed"] != float64(1) {
		t.Errorf("first log %v, want admin_id %s and changed 1", first, adminID)
	}
	if got, ok := first["registration_state"].(map[string]any); !ok || got["old"] != "closed" || got["new"] != "eng" {
		t.Errorf("first log registration_state %v, want old closed new eng", first["registration_state"])
	}
	if _, ok := first["reward_page_open"]; ok {
		t.Errorf("first log has reward_page_open, which did not change: %v", first)
	}
	if second["changed"] != float64(0) || second["registration_state"] != nil {
		t.Errorf("no-op log %v, want changed 0 and no fields", second)
	}
	if strings.Contains(logs.String(), "admin@example.com") {
		t.Errorf("logs contain an email: %s", logs)
	}
}

func TestUpdateToggles_UnknownRound(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	adminID := s.SeedUser(t, "admin@example.com")
	bad, on := settings.Round("external"), true

	_, err := settings.NewService(s.Pool).UpdateToggles(context.Background(), adminID, settings.Toggles{Round: &bad, RewardPageOpen: &on})
	if err == nil {
		t.Fatal("unknown round accepted")
	}
	var p *apierr.Problem
	if errors.As(err, &p) {
		t.Errorf("unknown round returned client error %v, want a 500: the API validates the value first", p.Code)
	}
	assertUnchanged(t, s.Pool)
}

func TestGet_MissingRowLogs(t *testing.T) {
	logs := captureLogs(t)
	s := apptest.NewServer(t)
	if _, err := s.Pool.Exec(context.Background(), "DELETE FROM site_settings"); err != nil {
		t.Fatalf("delete site_settings: %v", err)
	}
	if _, err := settings.NewService(s.Pool).Get(context.Background()); err == nil {
		t.Fatal("Get with no row returned no error")
	}
	entries := logEntries(t, logs, "site_settings_row_missing")
	if len(entries) != 1 || entries[0]["level"] != "ERROR" {
		t.Errorf("site_settings_row_missing logs %v, want one at ERROR", entries)
	}
}

func TestRequire_ReadError(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	svc := settings.NewService(s.Pool)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := svc.Require(ctx, func(db.SiteSetting) bool { return false })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v, want the wrapped read error", err)
	}
	var p *apierr.Problem
	if errors.As(err, &p) {
		t.Errorf("read error became client error %v, want a 500", p.Code)
	}
}
