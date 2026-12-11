package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

func newAPI(t *testing.T) (huma.API, *auth.Service) {
	t.Helper()
	apierr.Install()
	svc := auth.NewService(nil, nil, nil, auth.Config{SessionSecret: "test-session-secret-at-least-32-bytes"})
	return humachi.New(chi.NewRouter(), huma.DefaultConfig("test", "1")), svc
}

type pingOut struct{ Body struct{ OK bool } }

func ping(context.Context, *struct{}) (*pingOut, error) { return &pingOut{}, nil }

func serve(api huma.API, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	api.Adapter().ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestAccess_CheckAccessPanicsForOperationsOutsideAnAuthGroup(t *testing.T) {
	t.Parallel()
	api, svc := newAPI(t)
	open := svc.Group(api, auth.LevelNone, "/api")
	huma.Register(open, apierr.WithErrors(huma.Operation{OperationID: "open", Method: http.MethodGet, Path: "/open"}), ping)
	auth.CheckAccess(api)

	huma.Register(api, huma.Operation{OperationID: "forgot", Method: http.MethodGet, Path: "/forgot"}, ping)
	plain := huma.NewGroup(api, "/plain")
	huma.Register(plain, huma.Operation{OperationID: "plain", Method: http.MethodGet, Path: "/x"}, ping)
	defer func() {
		msg, _ := recover().(string)
		if !strings.Contains(msg, "GET /forgot") || !strings.Contains(msg, "GET /plain/x") || strings.Contains(msg, "/api/open") {
			t.Errorf("panic %q, want it to list GET /forgot and GET /plain/x only", msg)
		}
	}()
	auth.CheckAccess(api)
	t.Error("CheckAccess did not panic")
}

func TestAccess_GroupsEnforceTheirLevelWithoutAnyRootMiddleware(t *testing.T) {
	t.Parallel()
	api, svc := newAPI(t)
	huma.Register(svc.Group(api, auth.LevelNone, "/none"), apierr.WithErrors(huma.Operation{OperationID: "none", Method: http.MethodGet, Path: "/x"}), ping)
	for _, l := range []auth.Level{auth.LevelUser, auth.LevelAdmin, auth.LevelPending} {
		g := svc.Group(api, l, "/"+string(l))
		huma.Register(g, apierr.WithErrors(huma.Operation{OperationID: string(l), Method: http.MethodGet, Path: "/x"}), ping)
	}
	auth.CheckAccess(api)

	if rec := serve(api, http.MethodGet, "/none/x"); rec.Code != http.StatusOK {
		t.Errorf("level none: status %d, body %s", rec.Code, rec.Body)
	}
	for _, l := range []auth.Level{auth.LevelUser, auth.LevelAdmin, auth.LevelPending} {
		rec := serve(api, http.MethodGet, "/"+string(l)+"/x")
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `"code":"UNAUTHORIZED"`) {
			t.Errorf("level %s: status %d, body %s", l, rec.Code, rec.Body)
		}
	}
}

func TestAccess_GroupWithUnknownLevelPanics(t *testing.T) {
	t.Parallel()
	api, svc := newAPI(t)
	defer func() {
		if recover() == nil {
			t.Error("Group did not panic")
		}
	}()
	svc.Group(api, auth.Level("owner"), "/x")
}
