package me

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

type Profile struct {
	ID            uuid.UUID `json:"id"`
	Email         string    `json:"email"`
	UserType      string    `json:"userType" enum:"eng_student,chula_student,chula_staff,chula_alumni,other"`
	UserTypeOther *string   `json:"userTypeOther" doc:"Only when userType is other"`
	StudentID     *string   `json:"studentId" doc:"Only for students"`
	Year          *int16    `json:"year" doc:"Class year at sign-up. Only for students"`
	Faculty       *string   `json:"faculty" doc:"Faculty code, 21 is Engineering. Only for students"`
	EngGroup      *string   `json:"engGroup" doc:"Only for eng_student"`
	FirstName     string    `json:"firstName"`
	LastName      string    `json:"lastName"`
	Nickname      *string   `json:"nickname"`
	Phone         string    `json:"phone"`
	Gender        string    `json:"gender" enum:"male,female,lgbtq,unspecified"`
	InviteCode    string    `json:"inviteCode"`
	Role          string    `json:"role" enum:"user,staff,admin"`
	CreatedAt     time.Time `json:"createdAt"`
}

func NewProfile(u db.User) Profile {
	return Profile{
		ID:            u.ID,
		Email:         u.Email,
		UserType:      string(u.UserType),
		UserTypeOther: u.UserTypeOther,
		StudentID:     u.StudentID,
		Year:          u.Year,
		Faculty:       u.Faculty,
		EngGroup:      u.EngGroup,
		FirstName:     u.FirstName,
		LastName:      u.LastName,
		Nickname:      u.Nickname,
		Phone:         u.Phone,
		Gender:        u.Gender,
		InviteCode:    u.InviteCode,
		Role:          string(u.Role),
		CreatedAt:     u.CreatedAt.Time,
	}
}

type profileOutput struct {
	Body Profile
}

type updateInput struct {
	Body struct {
		FirstName *string `json:"firstName,omitempty" minLength:"1" maxLength:"100" pattern:"^\\S(.*\\S)?$" patternDescription:"no leading or trailing spaces"`
		LastName  *string `json:"lastName,omitempty" minLength:"1" maxLength:"100" pattern:"^\\S(.*\\S)?$" patternDescription:"no leading or trailing spaces"`
		Nickname  *string `json:"nickname,omitempty" maxLength:"50" pattern:"^(\\S(.*\\S)?)?$" patternDescription:"no leading or trailing spaces" doc:"Empty string removes the nickname"`
		Phone     *string `json:"phone,omitempty" pattern:"^0[0-9]{9}$" patternDescription:"10 digits starting with 0"`
		Gender    *string `json:"gender,omitempty" enum:"male,female,lgbtq,unspecified"`
	}
}

func Register(v1 huma.API, svc *Service) {
	huma.Register(v1, apierr.WithErrors(huma.Operation{
		OperationID: "me-get",
		Method:      http.MethodGet,
		Path:        "/me",
		Summary:     "Get the signed-in user's profile",
		Tags:        []string{"me"},
	}), func(ctx context.Context, _ *struct{}) (*profileOutput, error) {
		userID, err := auth.UserID(ctx)
		if err != nil {
			return nil, err
		}
		u, err := svc.Get(ctx, userID)
		if err != nil {
			return nil, err
		}
		return &profileOutput{Body: NewProfile(u)}, nil
	})

	huma.Register(v1, apierr.WithErrors(huma.Operation{
		OperationID: "me-update",
		Method:      http.MethodPatch,
		Path:        "/me",
		Summary:     "Edit the signed-in user's profile",
		Description: "Only the fields sent are changed. Only names, nickname, phone and gender can be edited.",
		Tags:        []string{"me"},
	}, apierr.BodyDocs(huma.ErrorDetail{Message: "expected string to be 10 digits starting with 0", Location: "body.phone", Value: "12345"})...), func(ctx context.Context, in *updateInput) (*profileOutput, error) {
		userID, err := auth.UserID(ctx)
		if err != nil {
			return nil, err
		}
		u, err := svc.Update(ctx, userID, ProfileUpdate{
			FirstName: in.Body.FirstName,
			LastName:  in.Body.LastName,
			Nickname:  in.Body.Nickname,
			Phone:     in.Body.Phone,
			Gender:    in.Body.Gender,
		})
		if err != nil {
			return nil, err
		}
		return &profileOutput{Body: NewProfile(u)}, nil
	})
}
