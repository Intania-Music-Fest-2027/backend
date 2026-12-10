package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/dashboard"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/invite"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/me"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/rank"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/settings"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/signup"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/clock"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/config"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/httpx"
)

type Deps struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
	Clock  clock.Clock
	OIDC   auth.OIDC
}

func New(cfg config.Config, deps Deps) http.Handler {
	apierr.Install()
	if deps.Clock == nil {
		deps.Clock = clock.System{}
	}

	r := chi.NewRouter()
	r.Use(httpx.Logger(deps.Logger))
	r.Use(httpx.Recoverer(deps.Logger))
	r.Use(httpx.CORS(cfg.CORSOrigins))
	authSvc := auth.NewService(deps.Pool, deps.OIDC, auth.Config{SessionSecret: cfg.SessionSecret, SecureCookies: cfg.IsProd()})
	r.Use(authSvc.Middleware)

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		apierr.Write(w, apierr.CodeNotFound, "The resource was not found.")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		apierr.Write(w, apierr.CodeMethodNotAllowed, "The method is not allowed for this resource.")
	})

	api := humachi.New(r, apiConfig(cfg))
	registerHealth(api, deps.Pool)
	v1 := huma.NewGroup(api, "/api/v1")
	admin := huma.NewGroup(api, "/api/v1/admin")
	registerRoutes(cfg, v1, admin, deps, authSvc)

	return r
}

func apiConfig(cfg config.Config) huma.Config {
	c := huma.DefaultConfig("Intania Music Fest API", "1.0.0")
	c.DocsRenderer = huma.DocsRendererScalar
	if cfg.IsProd() {
		c.DocsPath = ""
		c.OpenAPIPath = ""
		c.SchemasPath = ""
	}
	return c
}

func registerRoutes(cfg config.Config, v1, admin huma.API, deps Deps, authSvc *auth.Service) {
	auth.Register(v1, authSvc, cfg.FrontendURL)
	me.Register(v1, me.NewService(deps.Pool))
	settingsSvc := settings.NewService(deps.Pool)
	rankSvc := rank.NewService(deps.Pool, settingsSvc)
	rank.Register(v1, rankSvc)
	dashboardSvc := dashboard.NewService(deps.Pool)
	dashboard.Register(admin, dashboardSvc, authSvc)
	inviteSvc := invite.NewService(deps.Pool, cfg.FrontendURL)
	invite.Register(v1, inviteSvc)
	signup.Register(v1, signup.NewService(deps.Pool, settingsSvc, inviteSvc), authSvc)
}

type healthOutput struct {
	Body struct {
		Status string `json:"status"`
	}
}

func okOutput() *healthOutput {
	out := &healthOutput{}
	out.Body.Status = "ok"
	return out
}

func registerHealth(api huma.API, pool *pgxpool.Pool) {
	huma.Register(api, huma.Operation{
		OperationID: "healthz",
		Method:      http.MethodGet,
		Path:        "/healthz",
		Summary:     "Check that the server is up",
		Tags:        []string{"health"},
	}, func(context.Context, *struct{}) (*healthOutput, error) {
		return okOutput(), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "readyz",
		Method:      http.MethodGet,
		Path:        "/readyz",
		Summary:     "Check that the server can reach the database",
		Tags:        []string{"health"},
		Errors:      []int{http.StatusServiceUnavailable},
	}, func(ctx context.Context, _ *struct{}) (*healthOutput, error) {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if err := pool.Ping(pingCtx); err != nil {
			slog.WarnContext(ctx, "readiness check failed", "error", err)
			return nil, apierr.New(apierr.CodeNotReady, "The database is not reachable.")
		}
		return okOutput(), nil
	})
}
