package settings_test

import (
	"context"
	"errors"
	"net/http"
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
	if got := publicToggles(t, s); got != (toggles{}) {
		t.Fatalf("public before change %+v", got)
	}
	setDB(t, s.Pool, "reward_page_open = true")
	if got := publicToggles(t, s); got != (toggles{RewardPageOpen: true}) {
		t.Errorf("public after change %+v, want rewardPageOpen true", got)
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
		{http.MethodPatch, map[string]any{"roundEngOpen": true}},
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
