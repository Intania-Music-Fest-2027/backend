package participants

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

type listInput struct {
	Role     string `query:"role" enum:"user,staff,admin" doc:"Only users with this role"`
	UserType string `query:"userType" enum:"eng_student,chula_student,chula_staff,chula_alumni,other" doc:"Only users of this type"`
	Round    string `query:"round" enum:"eng,chula,external" doc:"Only users who signed up in this round"`
	Faculty  string `query:"faculty" pattern:"^[0-9]{2}$" example:"21" doc:"Only users of this 2-digit faculty code"`
	Year     int32  `query:"year" minimum:"1" maximum:"99" doc:"Only users in this class year"`
	Q        string `query:"q" maxLength:"100" doc:"Search text, any case. Matches part of the full name, nickname or email, or the start of the student id"`
	Limit    int32  `query:"limit" minimum:"1" maximum:"1000" default:"50" doc:"Rows per page"`
	Offset   int32  `query:"offset" minimum:"0" default:"0" doc:"Rows to skip"`
}

type listOutput struct {
	Body struct {
		Total int64     `json:"total" doc:"Users that match the filters, across all pages"`
		Users []userRow `json:"users" doc:"Newest sign-up first. Empty past the last page"`
	}
}

type userRow struct {
	ID        uuid.UUID `json:"id" format:"uuid"`
	FirstName string    `json:"firstName"`
	LastName  string    `json:"lastName"`
	Nickname  *string   `json:"nickname,omitempty" doc:"Missing when the user has no nickname"`
	Year      *int      `json:"year,omitempty" doc:"Class year. Missing for non-students"`
	Faculty   *string   `json:"faculty,omitempty" doc:"2-digit faculty code. Missing for non-students"`
	StudentID *string   `json:"studentId,omitempty" doc:"Missing for non-students"`
	UserType  string    `json:"userType" enum:"eng_student,chula_student,chula_staff,chula_alumni,other"`
	Role      string    `json:"role" enum:"user,staff,admin"`
	CreatedAt time.Time `json:"createdAt" doc:"Signed up at"`
}

type changeRoleInput struct {
	ID   uuid.UUID `path:"id" format:"uuid" doc:"User id"`
	Body struct {
		Role string `json:"role" enum:"user,staff,admin" doc:"New role: user (attendee), staff (scan pages) or admin (all back office)"`
	}
}

type changeRoleOutput struct {
	Body userRow
}

func Register(admin huma.API, svc *Service) {
	huma.Register(admin, apierr.WithErrors(huma.Operation{
		OperationID: "admin-list-users",
		Method:      http.MethodGet,
		Path:        "/users",
		Summary:     "List, filter and search users",
		Description: "Admin only. Lists users of every role, newest sign-up first. Filters are combined with AND.",
		Tags:        []string{"participants"},
	}, apierr.ValidationDoc(huma.ErrorDetail{Message: "expected number <= 1000", Location: "query.limit", Value: 5000})), func(ctx context.Context, in *listInput) (*listOutput, error) {
		page, err := svc.List(ctx, Filter{
			Role:     in.Role,
			UserType: in.UserType,
			Round:    in.Round,
			Faculty:  in.Faculty,
			Year:     in.Year,
			Search:   in.Q,
			Limit:    in.Limit,
			Offset:   in.Offset,
		})
		if err != nil {
			return nil, err
		}
		out := &listOutput{}
		out.Body.Total = page.Total
		out.Body.Users = make([]userRow, 0, len(page.Users))
		for _, u := range page.Users {
			out.Body.Users = append(out.Body.Users, userRow(u))
		}
		return out, nil
	})

	huma.Register(admin, apierr.WithErrors(huma.Operation{
		OperationID: "admin-change-user-role",
		Method:      http.MethodPatch,
		Path:        "/users/{id}/role",
		Summary:     "Change a user's role",
		Description: "Admin only. Applies from the user's next request, with no new sign-in. An admin cannot change their own role. Returns the user after the change.",
		Tags:        []string{"participants"},
	}, slices.Concat(
		[]apierr.Doc{
			apierr.NewDoc(apierr.CodeSelfRoleChange, selfRoleChangeDetail),
			apierr.NewDoc(apierr.CodeUserNotFound, userNotFoundDetail),
		},
		apierr.BodyDocs(huma.ErrorDetail{Message: "expected value to be one of \"user, staff, admin\"", Location: "body.role", Value: "owner"}),
	)...), func(ctx context.Context, in *changeRoleInput) (*changeRoleOutput, error) {
		adminID, err := auth.UserID(ctx)
		if err != nil {
			return nil, err
		}
		u, err := svc.ChangeRole(ctx, adminID, in.ID, in.Body.Role)
		if err != nil {
			return nil, err
		}
		return &changeRoleOutput{Body: userRow(u)}, nil
	})
}
