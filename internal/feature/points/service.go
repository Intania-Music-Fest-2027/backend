package points

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const AccountGoneDetail = "Your account no longer exists. Sign in again."

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

type Summary struct {
	Total        int64
	Invite       int64
	Invitee      int64
	Redeem       int64
	Activity     int64
	InvitedCount int64
}

func (s *Service) Summary(ctx context.Context, userID uuid.UUID) (Summary, error) {
	row, err := db.New(s.pool).GetPointsSummary(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Summary{}, apierr.New(apierr.CodeUnauthorized, AccountGoneDetail)
	}
	if err != nil {
		return Summary{}, fmt.Errorf("get points summary: %w", err)
	}
	return Summary{
		Total:        row.Total,
		Invite:       row.Invite,
		Invitee:      row.Invitee,
		Redeem:       row.Redeem,
		Activity:     row.Activity,
		InvitedCount: row.InvitedCount,
	}, nil
}
