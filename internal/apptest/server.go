package apptest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/app"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/clock"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/config"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/pgx"
)

type Server struct {
	URL    string
	Client *http.Client
	Pool   *pgxpool.Pool
}

type Option func(*app.Deps)

type fixedClock time.Time

func (c fixedClock) Now() time.Time {
	return time.Time(c)
}

func WithNow(now time.Time) Option {
	return func(d *app.Deps) {
		d.Clock = fixedClock(now)
	}
}

func NewServer(t testing.TB, opts ...Option) *Server {
	t.Helper()
	ctx := context.Background()

	dsn := DB(t)
	pool, err := pgx.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("open test pool: %v", err)
	}
	t.Cleanup(pool.Close)

	cfg := config.Config{Env: config.EnvDev, DatabaseURL: dsn}
	deps := app.Deps{Pool: pool, Logger: slog.New(slog.DiscardHandler), Clock: clock.System{}}
	for _, opt := range opts {
		opt(&deps)
	}
	srv := httptest.NewServer(app.New(cfg, deps))
	t.Cleanup(srv.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	return &Server{URL: srv.URL, Client: &http.Client{Jar: jar}, Pool: pool}
}
