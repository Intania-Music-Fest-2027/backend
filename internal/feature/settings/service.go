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

type Patch struct {
	Phase              *Phase
	GroupRankPageOpen  *bool
	RewardPageOpen     *bool
	EngInviterPoints   *int32
	EngInviteePoints   *int32
	OtherInviterPoints *int32
	OtherInviteePoints *int32
}

func PhaseOfRow(row db.GetSiteSettingsRow) Phase {
	return PhaseOf(row.RoundEngOpen, row.RoundChulaOpen, row.RoundExternalOpen)
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func (s *Service) Get(ctx context.Context) (db.GetSiteSettingsRow, error) {
	row, err := db.New(s.pool).GetSiteSettings(ctx)
	if err != nil {
		return db.GetSiteSettingsRow{}, readError(ctx, "get site settings", err)
	}
	return row, nil
}

func (s *Service) Require(ctx context.Context, flag func(db.GetSiteSettingsRow) bool) error {
	row, err := s.Get(ctx)
	if err != nil {
		return err
	}
	if !flag(row) {
		return apierr.New(apierr.CodeFeatureClosed, ClosedDetail)
	}
	return nil
}

func (s *Service) Update(ctx context.Context, adminID uuid.UUID, p Patch) (db.GetSiteSettingsRow, error) {
	params := db.UpdateSiteSettingsParams{
		GroupRankPageOpen:  p.GroupRankPageOpen,
		RewardPageOpen:     p.RewardPageOpen,
		EngInviterPoints:   p.EngInviterPoints,
		EngInviteePoints:   p.EngInviteePoints,
		OtherInviterPoints: p.OtherInviterPoints,
		OtherInviteePoints: p.OtherInviteePoints,
	}
	if p.Phase != nil {
		eng, chula, external := Rounds(*p.Phase)
		if PhaseOf(eng, chula, external) != *p.Phase {
			return db.GetSiteSettingsRow{}, fmt.Errorf("unknown phase %q", *p.Phase)
		}
		params.RoundEngOpen, params.RoundChulaOpen, params.RoundExternalOpen = &eng, &chula, &external
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return db.GetSiteSettingsRow{}, fmt.Errorf("begin update settings: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)

	old, err := q.LockSiteSettings(ctx)
	if err != nil {
		return db.GetSiteSettingsRow{}, readError(ctx, "lock site settings", err)
	}
	row, err := q.UpdateSiteSettings(ctx, params)
	if err != nil {
		return db.GetSiteSettingsRow{}, fmt.Errorf("update site settings: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return db.GetSiteSettingsRow{}, fmt.Errorf("commit update settings: %w", err)
	}

	changed := changes(db.GetSiteSettingsRow(old), db.GetSiteSettingsRow(row))
	attrs := append([]any{"admin_id", adminID, "changed", len(changed)}, changed...)
	slog.InfoContext(ctx, "settings_updated", attrs...)
	return db.GetSiteSettingsRow(row), nil
}

func readError(ctx context.Context, op string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		slog.ErrorContext(ctx, "site_settings_row_missing", "id", 1)
		return fmt.Errorf("%s: row missing: %w", op, err)
	}
	return fmt.Errorf("%s: %w", op, err)
}

func changes(old, cur db.GetSiteSettingsRow) []any {
	var attrs []any
	if o, c := PhaseOfRow(old), PhaseOfRow(cur); o != c {
		attrs = append(attrs, slog.Group("registration_phase", "old", string(o), "new", string(c)))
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
	points := []struct {
		name     string
		old, cur int32
	}{
		{"eng_inviter_points", old.EngInviterPoints, cur.EngInviterPoints},
		{"eng_invitee_points", old.EngInviteePoints, cur.EngInviteePoints},
		{"other_inviter_points", old.OtherInviterPoints, cur.OtherInviterPoints},
		{"other_invitee_points", old.OtherInviteePoints, cur.OtherInviteePoints},
	}
	for _, f := range points {
		if f.old != f.cur {
			attrs = append(attrs, slog.Group(f.name, "old", f.old, "new", f.cur))
		}
	}
	return attrs
}
