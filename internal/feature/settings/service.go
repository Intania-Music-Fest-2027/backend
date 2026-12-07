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
