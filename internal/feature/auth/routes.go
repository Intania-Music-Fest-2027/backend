package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

// TODO: confirm these paths with the frontend team. The frontend has no pages yet, and invite links use /web/register.
const (
	frontendHomePath   = "/"
	frontendSignupPath = "/register"
	frontendLoginPath  = "/login"
)

type loginInput struct {
	Account string `query:"account" enum:"student,other" default:"other" doc:"student: the Chula student button, Google shows only @student.chula.ac.th accounts. other: any Google account"`
}

type callbackInput struct {
	Code  string `query:"code" doc:"Set by Google"`
	State string `query:"state" doc:"Set by Google"`
	OAuth string `cookie:"imf_oauth" doc:"Set by the login endpoint"`
}

type redirectOutput struct {
	Location  string        `header:"Location"`
	SetCookie []http.Cookie `header:"Set-Cookie"`
}

type logoutOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
}

func Register(v1 huma.API, svc *Service, frontendURL string) {
	huma.Register(v1, apierr.WithErrors(huma.Operation{
		OperationID:   "auth-google-login",
		Method:        http.MethodGet,
		Path:          "/auth/google/login",
		Summary:       "Start Google sign-in",
		Description:   "Open this URL in the browser (a full page load, not fetch). It redirects to Google.",
		Tags:          []string{"auth"},
		DefaultStatus: http.StatusFound,
	}, apierr.ValidationDoc(huma.ErrorDetail{Message: "expected value to be one of \"student, other\"", Location: "query.account", Value: "everyone"})), func(_ context.Context, in *loginInput) (*redirectOutput, error) {
		authURL, cookie := svc.StartLogin(in.Account == "student")
		return &redirectOutput{Location: authURL, SetCookie: []http.Cookie{cookie}}, nil
	})

	huma.Register(v1, apierr.WithErrors(huma.Operation{
		OperationID: "auth-google-callback",
		Method:      http.MethodGet,
		Path:        "/auth/callback/google",
		Summary:     "Finish Google sign-in",
		Description: "Google redirects here. A known user gets a session cookie and is sent to the home page. " +
			"A new user whose round is open gets a sign-up cookie (30 minutes) and is sent to " + frontendSignupPath + ". " +
			"On failure the browser is sent to " + frontendLoginPath + "?error=CODE, where CODE is LOGIN_FAILED, STUDENT_ID_INVALID, " +
			"or REGISTRATION_CLOSED (a new user whose round is not open yet).",
		Tags:          []string{"auth"},
		DefaultStatus: http.StatusFound,
	}), func(ctx context.Context, in *callbackInput) (*redirectOutput, error) {
		out := &redirectOutput{SetCookie: []http.Cookie{svc.clearOAuthCookie()}}
		cookie, newUser, err := svc.FinishLogin(ctx, in.OAuth, in.State, in.Code)
		var p *apierr.Problem
		switch {
		case errors.As(err, &p):
			out.Location = frontendURL + frontendLoginPath + "?error=" + url.QueryEscape(string(p.Code))
		case err != nil:
			apierr.LogUnhandled(ctx, err)
			out.Location = frontendURL + frontendLoginPath + "?error=" + string(apierr.CodeLoginFailed)
		case newUser:
			out.Location = frontendURL + frontendSignupPath
			out.SetCookie = append(out.SetCookie, svc.ClearSessionCookie(), cookie)
		default:
			out.Location = frontendURL + frontendHomePath
			out.SetCookie = append(out.SetCookie, svc.ClearPendingCookie(), cookie)
		}
		return out, nil
	})

	huma.Register(v1, apierr.WithErrors(huma.Operation{
		OperationID:   "auth-logout",
		Method:        http.MethodPost,
		Path:          "/auth/logout",
		Summary:       "Sign out",
		Description:   "Clears the session and sign-up cookies. Always succeeds.",
		Tags:          []string{"auth"},
		DefaultStatus: http.StatusNoContent,
	}), func(context.Context, *struct{}) (*logoutOutput, error) {
		return &logoutOutput{SetCookie: []http.Cookie{svc.ClearSessionCookie(), svc.ClearPendingCookie()}}, nil
	})
}
