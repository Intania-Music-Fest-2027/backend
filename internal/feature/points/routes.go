package points

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

type summaryOutput struct {
	Body struct {
		Total        int64 `json:"total" example:"12" doc:"Points the user has now: the sum of every point transaction, including admin changes and points spent on rewards. Not always the sum of the fields below"`
		Invite       int64 `json:"invite" example:"8" doc:"Points from friends who signed up with the user's invite code"`
		Invitee      int64 `json:"invitee" example:"1" doc:"Bonus from entering a friend's invite code at sign-up"`
		Redeem       int64 `json:"redeem" example:"0" doc:"Points from redeem codes"`
		Activity     int64 `json:"activity" example:"3" doc:"Points from activity scans"`
		InvitedCount int64 `json:"invitedCount" example:"4" doc:"How many users signed up with the user's invite code"`
	}
}

type transactionOut struct {
	ID        uuid.UUID `json:"id" doc:"Point transaction id"`
	Amount    int32     `json:"amount" example:"2" doc:"Points added (positive) or taken away (negative)"`
	Source    string    `json:"source" enum:"inviter,invitee,redeem,scan,redemption,admin" example:"inviter" doc:"Where the points came from: inviter (a friend used your invite code), invitee (you used a friend's code at sign-up), redeem (a redeem code), scan (an activity scan), redemption (spent on a reward), admin (changed by an admin)"`
	Reason    *string   `json:"reason" required:"true" nullable:"true" doc:"Note on the change: the activity name for scan, the admin's note for admin (shown to the user as the admin wrote it), null for inviter and invitee"`
	CreatedAt time.Time `json:"createdAt" doc:"When the points changed"`
}

type historyOutput struct {
	Body struct {
		Transactions []transactionOut `json:"transactions" doc:"Every point change of the user, newest first"`
	}
}

func Register(user huma.API, svc *Service, userID func(context.Context) (uuid.UUID, error)) {
	huma.Register(user, apierr.WithErrors(huma.Operation{
		OperationID: "points-summary",
		Method:      http.MethodGet,
		Path:        "/me/points",
		Summary:     "Get the signed-in user's points",
		Description: "Total points and the points earned from each source, for the MY POINT card.",
		Tags:        []string{"points"},
	}), func(ctx context.Context, _ *struct{}) (*summaryOutput, error) {
		id, err := userID(ctx)
		if err != nil {
			return nil, err
		}
		sum, err := svc.Summary(ctx, id)
		if err != nil {
			return nil, err
		}
		out := &summaryOutput{}
		out.Body.Total = sum.Total
		out.Body.Invite = sum.Invite
		out.Body.Invitee = sum.Invitee
		out.Body.Redeem = sum.Redeem
		out.Body.Activity = sum.Activity
		out.Body.InvitedCount = sum.InvitedCount
		return out, nil
	})

	huma.Register(user, apierr.WithErrors(huma.Operation{
		OperationID: "points-history",
		Method:      http.MethodGet,
		Path:        "/me/points/history",
		Summary:     "List the signed-in user's point history",
		Description: "Every point change of the user, newest first, for the point history page.",
		Tags:        []string{"points"},
	}), func(ctx context.Context, _ *struct{}) (*historyOutput, error) {
		id, err := userID(ctx)
		if err != nil {
			return nil, err
		}
		txs, err := svc.History(ctx, id)
		if err != nil {
			return nil, err
		}
		out := &historyOutput{}
		out.Body.Transactions = make([]transactionOut, 0, len(txs))
		for _, t := range txs {
			out.Body.Transactions = append(out.Body.Transactions, transactionOut{
				ID:        t.ID,
				Amount:    t.Amount,
				Source:    t.Source,
				Reason:    t.Reason,
				CreatedAt: t.CreatedAt,
			})
		}
		return out, nil
	})
}
