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

	"github.com/Intania-Music-Fest-2027/backend/internal/platform/apierr"
	"github.com/Intania-Music-Fest-2027/backend/internal/platform/config"
	"github.com/Intania-Music-Fest-2027/backend/internal/platform/httpx"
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

	r.Get("/healthz", healthz)
	r.Get("/readyz", readyz(deps.Pool))

	api := humachi.New(r, apiConfig(cfg))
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

func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func readyz(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			slog.WarnContext(r.Context(), "readiness check failed", "error", err)
			apierr.Write(w, http.StatusServiceUnavailable, "not_ready", "The database is not reachable.")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}
}
