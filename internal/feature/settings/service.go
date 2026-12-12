package settings

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const ClosedDetail = "This feature isn't open yet."

type Toggles struct {
	Round             *Round
	GroupRankPageOpen *bool
	RewardPageOpen    *bool
}

func (t Toggles) Empty() bool {
	return t.Round == nil && t.GroupRankPageOpen == nil && t.RewardPageOpen == nil
}

func roundOfRow(r db.SiteSetting) Round {
	return roundOf(roundFlags{Eng: r.RoundEngOpen, Chula: r.RoundChulaOpen, External: r.RoundExternalOpen})
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func (s *Service) Get(ctx context.Context) (db.SiteSetting, error) {
	row, err := db.New(s.pool).GetSiteSettings(ctx)
	if err != nil {
		return db.SiteSetting{}, readError(ctx, "get site settings", err)
	}
	return row, nil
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
	params := db.UpdateFeatureTogglesParams{GroupRankPageOpen: t.GroupRankPageOpen, RewardPageOpen: t.RewardPageOpen}
	if t.Round != nil {
		f, ok := t.Round.flags()
		if !ok {
			return db.SiteSetting{}, fmt.Errorf("unknown round %q", *t.Round)
		}
		params.RoundEngOpen, params.RoundChulaOpen, params.RoundExternalOpen = &f.Eng, &f.Chula, &f.External
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return db.SiteSetting{}, fmt.Errorf("begin update settings: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)

	old, err := q.LockSiteSettings(ctx)
	if err != nil {
		return db.SiteSetting{}, readError(ctx, "lock site settings", err)
	}
	row, err := q.UpdateFeatureToggles(ctx, params)
	if err != nil {
		return db.SiteSetting{}, fmt.Errorf("update feature toggles: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return db.SiteSetting{}, fmt.Errorf("commit update settings: %w", err)
	}

	changed := changes(old, row)
	attrs := append([]any{"admin_id", adminID, "changed", len(changed)}, changed...)
	slog.InfoContext(ctx, "settings_updated", attrs...)
	return row, nil
}

func readError(ctx context.Context, op string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		slog.ErrorContext(ctx, "site_settings_row_missing", "id", 1)
		return fmt.Errorf("%s: row missing: %w", op, err)
	}
	return fmt.Errorf("%s: %w", op, err)
}

func changes(old, cur db.SiteSetting) []any {
	var attrs []any
	if o, c := roundOfRow(old), roundOfRow(cur); o != c {
		attrs = append(attrs, slog.Group("registration_state", "old", string(o), "new", string(c)))
	}
	fields := []struct {
		name     string
		old, cur bool
	}{
		{"group_rank_page_open", old.GroupRankPageOpen, cur.GroupRankPageOpen},
		{"reward_page_open", old.RewardPageOpen, cur.RewardPageOpen},
	}
	for _, f := range fields {
		if f.old != f.cur {
			attrs = append(attrs, slog.Group(f.name, "old", f.old, "new", f.cur))
		}
	}
	return attrs
}
