package signup

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/me"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

type signupInput struct {
	Body struct {
		FirstName     string  `json:"firstName" minLength:"1" maxLength:"100" pattern:"^\\S(.*\\S)?$" patternDescription:"no leading or trailing spaces"`
		LastName      string  `json:"lastName" minLength:"1" maxLength:"100" pattern:"^\\S(.*\\S)?$" patternDescription:"no leading or trailing spaces"`
		Nickname      *string `json:"nickname,omitempty" maxLength:"50" pattern:"^(\\S(.*\\S)?)?$" patternDescription:"no leading or trailing spaces"`
		Phone         string  `json:"phone" pattern:"^0[0-9]{9}$" patternDescription:"10 digits starting with 0"`
		Gender        string  `json:"gender" enum:"male,female,lgbtq,unspecified"`
		EngGroup      *string `json:"engGroup,omitempty" doc:"Required for Engineering students, not allowed for anyone else. A to T or Dog"`
		UserType      string  `json:"userType,omitempty" enum:"chula_staff,chula_alumni,other" doc:"Required for every account except @student.chula.ac.th, not allowed for students"`
		UserTypeOther *string `json:"userTypeOther,omitempty" minLength:"1" maxLength:"100" pattern:"^\\S(.*\\S)?$" patternDescription:"no leading or trailing spaces" doc:"Required when userType is other"`
		PDPAConsent   bool    `json:"pdpaConsent" doc:"Must be true"`
	}
}

type signupOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
	Body      me.Profile
}

func Register(v1 huma.API, svc *Service, authSvc *auth.Service) {
	huma.Register(v1, huma.Operation{
		OperationID: "signup",
		Method:      http.MethodPost,
		Path:        "/signup",
		Summary:     "Sign up after Google sign-in",
		Description: "Needs the sign-up cookie from the Google callback. User type, student id, faculty and class year come from the Google account. " +
			"On success the user is signed in: the session cookie is set and the sign-up cookie is cleared.",
		Tags:          []string{"signup"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict},
	}, func(ctx context.Context, in *signupInput) (*signupOutput, error) {
		email, err := auth.PendingEmail(ctx)
		if err != nil {
			return nil, err
		}
		if !in.Body.PDPAConsent {
			return nil, apierr.New(apierr.CodeValidationFailed, "Accept the PDPA consent to sign up.")
		}
		u, err := svc.SignUp(ctx, email, Input{
			Form: Form{
				UserType:      in.Body.UserType,
				UserTypeOther: in.Body.UserTypeOther,
				EngGroup:      in.Body.EngGroup,
			},
			FirstName: in.Body.FirstName,
			LastName:  in.Body.LastName,
			Nickname:  in.Body.Nickname,
			Phone:     in.Body.Phone,
			Gender:    in.Body.Gender,
		})
		if err != nil {
			return nil, err
		}
		return &signupOutput{
			SetCookie: []http.Cookie{authSvc.SessionCookie(u.ID), authSvc.ClearPendingCookie()},
			Body:      me.NewProfile(u),
		}, nil
	})
}
