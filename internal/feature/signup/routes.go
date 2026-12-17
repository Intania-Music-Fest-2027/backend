package signup

import (
	"context"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/invite"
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
		EngGroup      *string `json:"engGroup,omitempty" doc:"Required for Engineering students, not allowed for anyone else. One of A, B, C, Dog, E, F, G, H, J, K, L, M, N, P, Q, R, S, T"`
		UserType      string  `json:"userType,omitempty" enum:"chula_staff,chula_alumni,other" doc:"Required for every account except @student.chula.ac.th, not allowed for students"`
		UserTypeOther *string `json:"userTypeOther,omitempty" minLength:"1" maxLength:"100" pattern:"^\\S(.*\\S)?$" patternDescription:"no leading or trailing spaces" doc:"Required when userType is other"`
		PDPAConsent   bool    `json:"pdpaConsent" doc:"Must be true"`
		InviterCode   string  `json:"inviterCode,omitempty" maxLength:"20" doc:"Optional. The invite code of the person who invited this user, from the ?ref= of the invite link. Trimmed and upper-cased; blank means no inviter. A malformed code fails with 422 before the round or account is checked. An unknown code fails with 404 INVITE_NOT_FOUND. Either way nothing is saved"`
	}
}

type signupOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
	Body      me.Profile
}

type prefillOutput struct {
	Body struct {
		Email           string  `json:"email"`
		UserType        *string `json:"userType" enum:"eng_student,chula_student,chula_staff" doc:"Students: their fixed user type. @chula.ac.th: chula_staff, to pre-select. Anyone else: null"`
		CanPickUserType bool    `json:"canPickUserType" doc:"true: show the user type choice (chula_staff, chula_alumni, other) and send userType. false: students, don't send userType"`
		StudentID       *string `json:"studentId" doc:"Only for students"`
		Year            *int    `json:"year" doc:"Class year. Only for students"`
		Faculty         *string `json:"faculty" doc:"Faculty code, 21 is Engineering. Only for students"`
	}
}

func Register(v1 huma.API, svc *Service, authSvc *auth.Service) {
	huma.Register(v1, apierr.WithErrors(huma.Operation{
		OperationID: "signup-prefill",
		Method:      http.MethodGet,
		Path:        "/signup/prefill",
		Summary:     "Get what the sign-up form knows from the Google account",
		Description: "Needs the sign-up cookie from the Google callback. Use it to fill and pre-select the sign-up form.",
		Tags:        []string{"signup"},
	}), func(ctx context.Context, _ *struct{}) (*prefillOutput, error) {
		email, err := auth.PendingEmail(ctx)
		if err != nil {
			return nil, err
		}
		p, err := svc.Prefill(email)
		if err != nil {
			return nil, err
		}
		out := &prefillOutput{}
		out.Body.Email = p.Email
		out.Body.CanPickUserType = p.CanPickUserType
		if p.UserType != "" {
			out.Body.UserType = &p.UserType
		}
		if p.StudentID != "" {
			out.Body.StudentID, out.Body.Year, out.Body.Faculty = &p.StudentID, &p.Year, &p.Faculty
		}
		return out, nil
	})

	huma.Register(v1, apierr.WithErrors(huma.Operation{
		OperationID: "signup",
		Method:      http.MethodPost,
		Path:        "/signup",
		Summary:     "Sign up after Google sign-in",
		Description: "Needs the sign-up cookie from the Google callback. User type, student id, faculty and class year come from the Google account. " +
			"On success the user is signed in: the session cookie is set and the sign-up cookie is cleared. " +
			"With inviterCode, the inviter is linked and both sides get invite points in the same transaction.",
		Tags:          []string{"signup"},
		DefaultStatus: http.StatusCreated,
	}, slices.Concat(
		[]apierr.Doc{
			apierr.NewDoc(apierr.CodeRegistrationClosed, auth.RegistrationClosedDetail),
			apierr.NewDoc(apierr.CodeAlreadySignedUp, alreadySignedUpDetail),
			apierr.NewDoc(apierr.CodeInviteNotFound, invite.NotFoundDetail),
			apierr.NewDoc(apierr.CodeInviteLimitReached, invite.LimitReachedDetail),
		},
		apierr.BodyDocs(huma.ErrorDetail{Message: "expected string to be 10 digits starting with 0", Location: "body.phone", Value: "12345"}),
	)...), func(ctx context.Context, in *signupInput) (*signupOutput, error) {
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
			FirstName:   in.Body.FirstName,
			LastName:    in.Body.LastName,
			Nickname:    in.Body.Nickname,
			Phone:       in.Body.Phone,
			Gender:      in.Body.Gender,
			InviterCode: in.Body.InviterCode,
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
