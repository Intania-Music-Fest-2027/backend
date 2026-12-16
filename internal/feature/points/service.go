package points

import (
	"context"
	"errors"
	"fmt"
	"time"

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

type Transaction struct {
	ID        uuid.UUID
	Amount    int32
	Source    string
	Reason    *string
	CreatedAt time.Time
}

func (s *Service) History(ctx context.Context, userID uuid.UUID) ([]Transaction, error) {
	q := db.New(s.pool)
	rows, err := q.ListPointTransactions(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list point transactions: %w", err)
	}
	if len(rows) == 0 {
		exists, err := q.PointsUserExists(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("check user: %w", err)
		}
		if !exists {
			return nil, apierr.New(apierr.CodeUnauthorized, AccountGoneDetail)
		}
	}
	out := make([]Transaction, 0, len(rows))
	for _, r := range rows {
		out = append(out, Transaction{
			ID:        r.ID,
			Amount:    r.Amount,
			Source:    string(r.Source),
			Reason:    r.Reason,
			CreatedAt: r.CreatedAt.Time,
		})
	}
	return out, nil
}
