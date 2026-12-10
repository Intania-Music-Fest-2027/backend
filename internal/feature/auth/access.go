package auth

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

type Level string

const (
	LevelNone    Level = "none"
	LevelUser    Level = "user"
	LevelAdmin   Level = "admin"
	LevelPending Level = "pending"
)

const levelKey = "auth.level"

const (
	schemeSession = "session"
	schemeSignup  = "signup"
	scopeAdmin    = "admin"
)

func SecuritySchemes() map[string]*huma.SecurityScheme {
	return map[string]*huma.SecurityScheme{
		schemeSession: {
			Type:        "apiKey",
			In:          "cookie",
			Name:        sessionCookie,
			Description: "Session cookie set after Google sign-in. Admin routes also need users.role = admin.",
		},
		schemeSignup: {
			Type:        "apiKey",
			In:          "cookie",
			Name:        pendingCookie,
			Description: "Sign-up cookie set by the Google callback for a user who has not signed up yet.",
		},
	}
}

func security(l Level) []map[string][]string {
	switch l {
	case LevelNone:
		return []map[string][]string{}
	case LevelUser:
		return []map[string][]string{{schemeSession: {}}}
	case LevelAdmin:
		return []map[string][]string{{schemeSession: {scopeAdmin}}}
	case LevelPending:
		return []map[string][]string{{schemeSignup: {}}}
	}
	panic(fmt.Sprintf("auth: unknown level %q", l))
}

func levelOf(op *huma.Operation) (Level, bool) {
	level, ok := op.Metadata[levelKey].(Level)
	if !ok || !levelEqual(op.Security, security(level)) {
		return "", false
	}
	return level, true
}

func levelEqual(a, b []map[string][]string) bool {
	if a == nil || b == nil {
		return false
	}
	return slices.EqualFunc(a, b, func(x, y map[string][]string) bool {
		if len(x) != len(y) {
			return false
		}
		for k, xv := range x {
			yv, ok := y[k]
			if !ok || !slices.Equal(xv, yv) {
				return false
			}
		}
		return true
	})
}

func levelDocs(l Level) []apierr.Doc {
	switch l {
	case LevelUser:
		return []apierr.Doc{apierr.NewDoc(apierr.CodeUnauthorized, NotSignedInDetail)}
	case LevelAdmin:
		return []apierr.Doc{
			apierr.NewDoc(apierr.CodeUnauthorized, NotSignedInDetail),
			apierr.NewDoc(apierr.CodeForbidden, AdminOnlyDetail),
		}
	case LevelPending:
		return []apierr.Doc{apierr.NewDoc(apierr.CodeUnauthorized, SignInBeforeSignUpDetail)}
	}
	return nil
}

func (s *Service) Group(parent huma.API, level Level, prefixes ...string) huma.API {
	security(level)
	g := huma.NewGroup(parent, prefixes...)
	g.UseModifier(func(o *huma.Operation, next func(*huma.Operation)) {
		op := *o
		op.Security = security(level)
		op.Metadata = maps.Clone(op.Metadata)
		if op.Metadata == nil {
			op.Metadata = map[string]any{}
		}
		op.Metadata[levelKey] = level
		op = apierr.WithErrors(op, levelDocs(level)...)
		next(&op)
	})
	if level != LevelNone {
		g.UseMiddleware(s.enforce(g, level))
	}
	return g
}

func CheckAccess(api huma.API) {
	var missing []string
	for path, item := range api.OpenAPI().Paths {
		for _, op := range []*huma.Operation{item.Get, item.Put, item.Post, item.Delete, item.Options, item.Head, item.Patch, item.Trace} {
			if op == nil {
				continue
			}
			if _, ok := levelOf(op); !ok {
				missing = append(missing, op.Method+" "+path)
			}
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		panic("auth: operations registered outside an auth group (Service.Group): " + strings.Join(missing, ", "))
	}
}

func (s *Service) enforce(api huma.API, level Level) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		var err error
		switch level {
		case LevelUser:
			_, err = UserID(ctx.Context())
		case LevelPending:
			_, err = PendingEmail(ctx.Context())
		case LevelAdmin:
			err = s.RequireAdmin(ctx.Context())
		default:
			err = fmt.Errorf("auth: unknown level %q", level)
		}
		if err == nil {
			next(ctx)
			return
		}
		var se huma.StatusError
		if !errors.As(err, &se) {
			se = huma.NewErrorWithContext(ctx, http.StatusInternalServerError, "unexpected error occurred", err)
		}
		writeError(api, ctx, se)
	}
}

func writeError(api huma.API, ctx huma.Context, se huma.StatusError) {
	status := se.GetStatus()
	ct, err := api.Negotiate(ctx.Header("Accept"))
	if err != nil {
		ct = "application/json"
	}
	if f, ok := se.(huma.ContentTypeFilter); ok {
		ct = f.ContentType(ct)
	}
	ctx.SetHeader("Content-Type", ct)
	body, err := api.Transform(ctx, strconv.Itoa(status), se)
	if err != nil {
		ctx.SetStatus(status)
		return
	}
	ctx.SetStatus(status)
	_ = api.Marshal(ctx.BodyWriter(), ct, body)
}
