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

	"github.com/Intania-Music-Fest-2027/backend/internal/feature/activities"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/dashboard"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/invite"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/me"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/participants"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/points"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/rank"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/settings"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/signup"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/clock"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/config"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/httpx"
)

const (
	requestTimeout  = 10 * time.Second
	callbackTimeout = 20 * time.Second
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
	r.Use(httpx.Timeout(requestTimeout, map[string]time.Duration{"/v1/auth/callback/google": callbackTimeout}))
	r.Use(httpx.CORS(cfg.IsProd()))
	r.Use(httpx.OriginCheck(cfg.IsProd()))
	settingsSvc := settings.NewService(deps.Pool)
	sameSite, secure := cfg.CookiePolicy()
	authSvc := auth.NewService(deps.Pool, deps.OIDC, settingsSvc, auth.Config{SessionSecret: cfg.SessionSecret, SameSite: sameSite, Secure: secure})
	r.Use(authSvc.SessionMiddleware)

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		apierr.Write(w, apierr.CodeNotFound, "The resource was not found.")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		apierr.Write(w, apierr.CodeMethodNotAllowed, "The method is not allowed for this resource.")
	})

	api := humachi.New(r, apiConfig(cfg))
	api.OpenAPI().Components.SecuritySchemes = auth.SecuritySchemes()
	registerRoutes(cfg, api, deps, authSvc, settingsSvc)
	auth.CheckAccess(api)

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

func registerRoutes(cfg config.Config, api huma.API, deps Deps, authSvc *auth.Service, settingsSvc *settings.Service) {
	root := authSvc.Group(api, auth.LevelNone)
	public := authSvc.Group(api, auth.LevelNone, "/v1")
	user := authSvc.Group(api, auth.LevelUser, "/v1")
	pending := authSvc.Group(api, auth.LevelPending, "/v1")
	admin := authSvc.Group(api, auth.LevelAdmin, "/v1/admin")

	inviteSvc := invite.NewService(deps.Pool, cfg.FrontendURL)

	registerHealth(root, deps.Pool)

	auth.Register(public, authSvc, cfg.FrontendURL)

	me.Register(user, me.NewService(deps.Pool))
	rank.Register(user, rank.NewService(deps.Pool, settingsSvc))
	activities.Register(user, activities.NewService(deps.Pool, activities.RejectAllQR{}))

	signup.Register(pending, signup.NewService(deps.Pool, settingsSvc, inviteSvc), authSvc)

	invite.Register(public, user, admin, inviteSvc)
	points.Register(user, points.NewService(deps.Pool), auth.UserID)
	settings.Register(public, admin, settingsSvc, auth.UserID)

	dashboard.Register(admin, dashboard.NewService(deps.Pool))
	participants.Register(admin, participants.NewService(deps.Pool))
}

const notReadyDetail = "The database is not reachable."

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
	huma.Register(api, apierr.WithErrors(huma.Operation{
		OperationID: "healthz",
		Method:      http.MethodGet,
		Path:        "/healthz",
		Summary:     "Check that the server is up",
		Tags:        []string{"health"},
	}), func(context.Context, *struct{}) (*healthOutput, error) {
		return okOutput(), nil
	})

	huma.Register(api, apierr.WithErrors(huma.Operation{
		OperationID: "readyz",
		Method:      http.MethodGet,
		Path:        "/readyz",
		Summary:     "Check that the server can reach the database",
		Tags:        []string{"health"},
	}, apierr.NewDoc(apierr.CodeNotReady, notReadyDetail)), func(ctx context.Context, _ *struct{}) (*healthOutput, error) {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if err := pool.Ping(pingCtx); err != nil {
			slog.WarnContext(ctx, "readiness check failed", "error", err)
			return nil, apierr.New(apierr.CodeNotReady, notReadyDetail)
		}
		return okOutput(), nil
	})
}
