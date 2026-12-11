package settings

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/clock"
)

const TTL = 5 * time.Second

const ClosedDetail = "This feature isn't open yet."

type Toggles struct {
	RoundEngOpen      *bool
	RoundChulaOpen    *bool
	RoundExternalOpen *bool
	GroupRankPageOpen *bool
	RewardPageOpen    *bool
}

func (t Toggles) Empty() bool {
	return t.RoundEngOpen == nil && t.RoundChulaOpen == nil && t.RoundExternalOpen == nil &&
		t.GroupRankPageOpen == nil && t.RewardPageOpen == nil
}

type Service struct {
	pool  *pgxpool.Pool
	clock clock.Clock
	load  func(context.Context) (db.SiteSetting, error)

	mu        sync.RWMutex
	cached    db.SiteSetting
	fetchedAt time.Time
	valid     bool
	gen       uint64
}

func NewService(pool *pgxpool.Pool, clk clock.Clock) *Service {
	return &Service{
		pool:  pool,
		clock: clk,
		load:  func(ctx context.Context) (db.SiteSetting, error) { return db.New(pool).GetSiteSettings(ctx) },
	}
}

func (s *Service) Get(ctx context.Context) (db.SiteSetting, error) {
	now := s.clock.Now()
	s.mu.RLock()
	if s.valid && now.Sub(s.fetchedAt) < TTL {
		row := s.cached
		s.mu.RUnlock()
		return row, nil
	}
	gen := s.gen
	s.mu.RUnlock()

	row, err := s.Fresh(ctx)
	if err != nil {
		return db.SiteSetting{}, err
	}

	s.mu.Lock()
	if s.gen == gen {
		s.cached, s.fetchedAt, s.valid = row, now, true
	}
	s.mu.Unlock()
	return row, nil
}

func (s *Service) Fresh(ctx context.Context) (db.SiteSetting, error) {
	row, err := s.load(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		slog.ErrorContext(ctx, "site_settings_row_missing", "id", 1)
		return db.SiteSetting{}, fmt.Errorf("site settings row missing: %w", err)
	}
	if err != nil {
		return db.SiteSetting{}, fmt.Errorf("get site settings: %w", err)
	}
	return row, nil
}

func (s *Service) Invalidate() {
	s.mu.Lock()
	s.valid = false
	s.gen++
	s.mu.Unlock()
}

func (s *Service) Require(ctx context.Context, flag func(db.SiteSetting) bool) error {
	row, err := s.Get(ctx)
	if err != nil {
		return err
	}
	if !flag(row) {
		return apierr.New(apierr.CodeFeatureClosed, ClosedDetail)
	}
	return nil
}

func (s *Service) UpdateToggles(ctx context.Context, adminID uuid.UUID, t Toggles) (db.SiteSetting, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return db.SiteSetting{}, fmt.Errorf("begin update settings: %w", err)
	}
	defer tx.Rollback(ctx)
	q := db.New(tx)

	old, err := q.LockSiteSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		slog.ErrorContext(ctx, "site_settings_row_missing", "id", 1)
		return db.SiteSetting{}, fmt.Errorf("site settings row missing: %w", err)
	}
	if err != nil {
		return db.SiteSetting{}, fmt.Errorf("lock site settings: %w", err)
	}
	row, err := q.UpdateFeatureToggles(ctx, db.UpdateFeatureTogglesParams{
		RoundEngOpen:      t.RoundEngOpen,
		RoundChulaOpen:    t.RoundChulaOpen,
		RoundExternalOpen: t.RoundExternalOpen,
		GroupRankPageOpen: t.GroupRankPageOpen,
		RewardPageOpen:    t.RewardPageOpen,
	})
	if err != nil {
		return db.SiteSetting{}, fmt.Errorf("update feature toggles: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return db.SiteSetting{}, fmt.Errorf("commit update settings: %w", err)
	}
	s.Invalidate()

	changed := changes(old, row)
	attrs := append([]any{"admin_id", adminID, "changed", len(changed)}, changed...)
	slog.InfoContext(ctx, "settings_updated", attrs...)
	return row, nil
}

func changes(old, cur db.SiteSetting) []any {
	fields := []struct {
		name     string
		old, cur bool
	}{
		{"round_eng_open", old.RoundEngOpen, cur.RoundEngOpen},
		{"round_chula_open", old.RoundChulaOpen, cur.RoundChulaOpen},
		{"round_external_open", old.RoundExternalOpen, cur.RoundExternalOpen},
		{"group_rank_page_open", old.GroupRankPageOpen, cur.GroupRankPageOpen},
		{"reward_page_open", old.RewardPageOpen, cur.RewardPageOpen},
	}
	var attrs []any
	for _, f := range fields {
		if f.old != f.cur {
			attrs = append(attrs, slog.Group(f.name, "old", f.old, "new", f.cur))
		}
	}
	return attrs
}
