package invite

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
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

type summaryOutput struct {
	Body struct {
		InviteCode      string  `json:"inviteCode" example:"38KHWR" doc:"The signed-in user's own invite code"`
		InviteLink      string  `json:"inviteLink" doc:"Sign-up link with the invite code, for sharing"`
		InvitedCount    int64   `json:"invitedCount" doc:"How many users signed up with this user's code"`
		InvitePoints    int64   `json:"invitePoints" doc:"Points this user earned from friends who used the code. Does not include the bonus for using someone else's code"`
		Invited         bool    `json:"invited" doc:"True when this user signed up with someone else's code"`
		InviterNickname *string `json:"inviterNickname,omitempty" doc:"Nickname of the user who invited this user. Missing when not invited or the inviter has no nickname"`
	}
}

func Register(public, user huma.API, svc *Service) {
	huma.Register(public, apierr.WithErrors(huma.Operation{
		OperationID: "invite-preview",
		Method:      http.MethodGet,
		Path:        "/invite/{code}",
		Summary:     "Check an invite code before sign-up",
		Description: "Returns 200 for both known and unknown codes, so the endpoint cannot be used to tell which codes exist.",
		Tags:        []string{"invite"},
	}, apierr.ValidationDoc(huma.ErrorDetail{Message: "expected string to match pattern ^[0-9A-Za-z]{6}$", Location: "path.code", Value: "abc"})), func(ctx context.Context, in *previewInput) (*previewOutput, error) {
		p, err := svc.Preview(ctx, in.Code)
		if err != nil {
			return nil, err
		}
		out := &previewOutput{}
		out.Body.Valid = p.Valid
		out.Body.InviterNickname = p.InviterNickname
		return out, nil
	})
	huma.Register(user, apierr.WithErrors(huma.Operation{
		OperationID: "invite-summary",
		Method:      http.MethodGet,
		Path:        "/me/invite",
		Summary:     "Get the signed-in user's invite code and invite stats",
		Tags:        []string{"invite"},
	}), func(ctx context.Context, _ *struct{}) (*summaryOutput, error) {
		userID, err := auth.UserID(ctx)
		if err != nil {
			return nil, err
		}
		sum, err := svc.Summary(ctx, userID)
		if err != nil {
			return nil, err
		}
		out := &summaryOutput{}
		out.Body.InviteCode = sum.InviteCode
		out.Body.InviteLink = sum.InviteLink
		out.Body.InvitedCount = sum.InvitedCount
		out.Body.InvitePoints = sum.InvitePoints
		out.Body.Invited = sum.Invited
		out.Body.InviterNickname = sum.InviterNickname
		return out, nil
	})
}
