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

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/config"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/httpx"
)

type Deps struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
}

func New(cfg config.Config, deps Deps) http.Handler {
	apierr.Install()

	r := chi.NewRouter()
	r.Use(httpx.Logger(deps.Logger))
	r.Use(httpx.Recoverer(deps.Logger))
	r.Use(httpx.CORS(cfg.CORSOrigins))

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		apierr.Write(w, http.StatusNotFound, "not_found", "The resource was not found.")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		apierr.Write(w, http.StatusMethodNotAllowed, "method_not_allowed", "The method is not allowed for this resource.")
	})

	api := humachi.New(r, apiConfig(cfg))
	registerHealth(api, deps.Pool)
	v1 := huma.NewGroup(api, "/api/v1")
	admin := huma.NewGroup(api, "/api/v1/admin")
	registerRoutes(v1, admin, deps)

	return r
}

func apiConfig(cfg config.Config) huma.Config {
	c := huma.DefaultConfig("Intania Music Fest API", "1.0.0")
	if cfg.IsProd() {
		c.DocsPath = ""
		c.OpenAPIPath = ""
		c.SchemasPath = ""
	}
	return c
}

func registerRoutes(v1, admin huma.API, deps Deps) {}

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
			return nil, &apierr.Problem{
				Title:  http.StatusText(http.StatusServiceUnavailable),
				Status: http.StatusServiceUnavailable,
				Detail: "The database is not reachable.",
				Code:   "not_ready",
			}
		}
		return okOutput(), nil
	})
}
