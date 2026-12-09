package invite

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

type previewInput struct {
	Code string `path:"code" pattern:"^[0-9A-Za-z]{6}$" example:"AB12CD" doc:"Invite code from the share link, 6 letters or digits, any case"`
}

type previewOutput struct {
	Body struct {
		Valid           bool    `json:"valid" doc:"True when the code belongs to a user"`
		InviterNickname *string `json:"inviterNickname,omitempty" doc:"Nickname of the code owner. Missing when the code is not valid or the owner has no nickname"`
	}
}

// TODO: register GET /me/invite (Service.Summary) and POST /me/invite (Service.Redeem) when the auth module exists
func Register(v1 huma.API, svc *Service) {
	huma.Register(v1, huma.Operation{
		OperationID: "invite-preview",
		Method:      http.MethodGet,
		Path:        "/invite/{code}",
		Summary:     "Check an invite code before sign-up",
		Description: "Returns 200 for both known and unknown codes, so the endpoint cannot be used to tell which codes exist.",
		Tags:        []string{"invite"},
	}, func(ctx context.Context, in *previewInput) (*previewOutput, error) {
		p, err := svc.Preview(ctx, in.Code)
		if err != nil {
			return nil, err
		}
		out := &previewOutput{}
		out.Body.Valid = p.Valid
		out.Body.InviterNickname = p.InviterNickname
		return out, nil
	})
}
