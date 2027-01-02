package invite

import (
	"context"
	"net/http"
	"slices"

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
		InvitedCount    int64   `json:"invitedCount" doc:"How many users used this user's code"`
		InvitePoints    int64   `json:"invitePoints" doc:"Points this user earned from friends who used the code. Does not include the bonus for using someone else's code"`
		Invited         bool    `json:"invited" doc:"True when this user used someone else's code and that user's account still exists"`
		InviterNickname *string `json:"inviterNickname,omitempty" doc:"Nickname of the user who invited this user. Missing when not invited or the inviter has no nickname"`
	}
}

type applyInput struct {
	Body struct {
		Code string `json:"code" maxLength:"20" example:"38KHWR" doc:"Another user's invite code. Trimmed and upper-cased, then 6 letters or digits"`
	}
}

type applyOutput struct {
	Body struct {
		Points          int32   `json:"points" example:"2" doc:"Points the signed-in user earned. Can be 0"`
		InviterNickname *string `json:"inviterNickname,omitempty" doc:"Nickname of the code owner. Missing when the owner has no nickname"`
	}
}

type inviterRankInput struct {
	Limit  int32 `query:"limit" minimum:"1" maximum:"1000" default:"50" doc:"Rows per page"`
	Offset int32 `query:"offset" minimum:"0" default:"0" doc:"Rows to skip"`
}

type inviterRankOutput struct {
	Body struct {
		Total    int64        `json:"total" doc:"All users, across all pages"`
		Inviters []inviterRow `json:"inviters" doc:"Users, most invited users first. Empty past the last page"`
	}
}

type inviterRow struct {
	Rank         int64   `json:"rank" doc:"Position by invitedCount. Users with the same count share a rank (1, 2, 2, 4)"`
	UserID       string  `json:"userId" format:"uuid" doc:"User id"`
	FirstName    string  `json:"firstName"`
	LastName     string  `json:"lastName"`
	Nickname     *string `json:"nickname,omitempty" doc:"Missing when the user has no nickname"`
	StudentID    *string `json:"studentId,omitempty" doc:"Missing for non-students"`
	Year         *int    `json:"year,omitempty" doc:"Class year. Missing for non-students"`
	Faculty      *string `json:"faculty,omitempty" doc:"2-digit faculty code. Missing for non-students"`
	EngGroup     *string `json:"engGroup,omitempty" doc:"Engineering group. Only for eng_student"`
	UserType     string  `json:"userType" enum:"eng_student,chula_student,chula_staff,chula_alumni,other"`
	InvitedCount int64   `json:"invitedCount" doc:"Users who used this user's code"`
	InvitePoints int64   `json:"invitePoints" doc:"Points this user earned from inviting. Kept when an invitee is deleted"`
}

func Register(public, user, admin huma.API, svc *Service) {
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
	huma.Register(user, apierr.WithErrors(huma.Operation{
		OperationID: "invite-apply",
		Method:      http.MethodPost,
		Path:        "/me/invite",
		Summary:     "Enter an invite code after sign-up",
		Description: "For a signed-in user who has not used an invite code yet. Both sides get invite points. Open in every registration phase.",
		Tags:        []string{"invite"},
	}, slices.Concat(
		[]apierr.Doc{
			apierr.NewDoc(apierr.CodeInviteNotFound, NotFoundDetail),
			apierr.NewDoc(apierr.CodeSelfInvite, selfInviteDetail),
			apierr.NewDoc(apierr.CodeAlreadyInvited, alreadyInvitedDetail),
			apierr.NewDoc(apierr.CodeInviteLimitReached, LimitReachedDetail),
		},
		apierr.BodyDocs(huma.ErrorDetail{Message: "expected length <= 20", Location: "body.code", Value: "ABCDEFGHIJKLMNOPQRSTU"}),
	)...), func(ctx context.Context, in *applyInput) (*applyOutput, error) {
		userID, err := auth.UserID(ctx)
		if err != nil {
			return nil, err
		}
		res, err := svc.ApplyLate(ctx, userID, in.Body.Code)
		if err != nil {
			return nil, err
		}
		out := &applyOutput{}
		out.Body.Points = res.InviteePoints
		out.Body.InviterNickname = res.InviterNickname
		return out, nil
	})
	huma.Register(admin, apierr.WithErrors(huma.Operation{
		OperationID: "admin-inviter-rank",
		Method:      http.MethodGet,
		Path:        "/invite/rank",
		Summary:     "Rank users by how many users they invited",
		Description: "Admin only. Lists every user of every role, most invited users first. Users who invited nobody have invitedCount 0. Users with the same count share a rank; among them, more invite points come first.",
		Tags:        []string{"invite"},
	}, apierr.ValidationDoc(huma.ErrorDetail{Message: "expected number <= 1000", Location: "query.limit", Value: 5000})), func(ctx context.Context, in *inviterRankInput) (*inviterRankOutput, error) {
		page, err := svc.InviterRank(ctx, in.Limit, in.Offset)
		if err != nil {
			return nil, err
		}
		out := &inviterRankOutput{}
		out.Body.Total = page.Total
		out.Body.Inviters = make([]inviterRow, 0, len(page.Inviters))
		for _, inv := range page.Inviters {
			out.Body.Inviters = append(out.Body.Inviters, inviterRow{
				Rank:         inv.Rank,
				UserID:       inv.UserID.String(),
				FirstName:    inv.FirstName,
				LastName:     inv.LastName,
				Nickname:     inv.Nickname,
				StudentID:    inv.StudentID,
				Year:         inv.Year,
				Faculty:      inv.Faculty,
				EngGroup:     inv.EngGroup,
				UserType:     inv.UserType,
				InvitedCount: inv.InvitedCount,
				InvitePoints: inv.InvitePoints,
			})
		}
		return out, nil
	})
}
