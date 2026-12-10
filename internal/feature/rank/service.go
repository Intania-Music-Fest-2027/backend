package rank

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/settings"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const closedDetail = "Group rank isn't open right now."

type Service struct {
	pool     *pgxpool.Pool
	settings *settings.Service
}

func NewService(pool *pgxpool.Pool, settingsSvc *settings.Service) *Service {
	return &Service{pool: pool, settings: settingsSvc}
}

func (s *Service) Groups(ctx context.Context) ([]Row, error) {
	site, err := s.settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	if settings.PhaseOfRow(site) != settings.PhaseEng || !site.GroupRankPageOpen {
		return nil, apierr.New(apierr.CodeRankClosed, closedDetail)
	}
	counted, err := db.New(s.pool).CountUsersByEngGroup(ctx)
	if err != nil {
		return nil, fmt.Errorf("count users by eng group: %w", err)
	}
	counts := make(map[string]int, len(counted))
	for _, c := range counted {
		if c.EngGroup != nil {
			counts[*c.EngGroup] = int(c.Members)
		}
	}
	return Ranked(EngGroups, counts), nil
}
