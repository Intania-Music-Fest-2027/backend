package points

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
)

type Entry struct {
	UserID    uuid.UUID
	Amount    int32
	Source    db.PointSource
	RefID     *uuid.UUID
	Reason    *string
	CreatedBy *uuid.UUID
}

func Add(ctx context.Context, q *db.Queries, e Entry) (uuid.UUID, error) {
	id, err := q.InsertPointTransaction(ctx, db.InsertPointTransactionParams{
		UserID:    e.UserID,
		Amount:    e.Amount,
		Source:    e.Source,
		RefID:     e.RefID,
		Reason:    e.Reason,
		CreatedBy: e.CreatedBy,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("insert point transaction: %w", err)
	}
	return id, nil
}
