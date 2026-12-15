package points

import (
	"context"
	"net/http"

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
}
