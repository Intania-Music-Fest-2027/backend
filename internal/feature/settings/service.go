package settings

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
)

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func (s *Service) Get(ctx context.Context) (db.SiteSetting, error) {
	row, err := db.New(s.pool).GetSiteSettings(ctx)
	if err != nil {
		return db.SiteSetting{}, fmt.Errorf("get site settings: %w", err)
	}
	return row, nil
}

type Patch struct {
	Phase             *Phase
	GroupRankPageOpen *bool
	RewardPageOpen    *bool
}

func (s *Service) Update(ctx context.Context, p Patch) (db.SiteSetting, error) {
	params := db.UpdateSiteSettingsParams{
		GroupRankPageOpen: p.GroupRankPageOpen,
		RewardPageOpen:    p.RewardPageOpen,
	}
	if p.Phase != nil {
		eng, chula, external := Rounds(*p.Phase)
		params.RoundEngOpen, params.RoundChulaOpen, params.RoundExternalOpen = &eng, &chula, &external
	}
	row, err := db.New(s.pool).UpdateSiteSettings(ctx, params)
	if err != nil {
		return db.SiteSetting{}, fmt.Errorf("update site settings: %w", err)
	}
	return row, nil
}

func PhaseOfRow(row db.SiteSetting) Phase {
	return PhaseOf(row.RoundEngOpen, row.RoundChulaOpen, row.RoundExternalOpen)
}
