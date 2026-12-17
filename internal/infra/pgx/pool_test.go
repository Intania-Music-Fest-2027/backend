package pgx_test

import (
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/pgx"
)

func TestNewPool_ConnectTimeoutDefault(t *testing.T) {
	t.Parallel()
	pool := newTestPool(t, databaseURL(t))
	if got := pool.Config().ConnConfig.ConnectTimeout; got != 5*time.Second {
		t.Errorf("ConnectTimeout = %v, want 5s", got)
	}
}

func TestNewPool_ConnectTimeoutFromURL(t *testing.T) {
	t.Parallel()
	u, err := url.Parse(databaseURL(t))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("connect_timeout", "1")
	u.RawQuery = q.Encode()

	pool := newTestPool(t, u.String())
	if got := pool.Config().ConnConfig.ConnectTimeout; got != 1*time.Second {
		t.Errorf("ConnectTimeout = %v, want 1s", got)
	}
}

func databaseURL(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Fatal("DATABASE_URL is not set. Run `make test`, or start the database with `make db-up` and set DATABASE_URL, for example postgres://imf:imf@localhost:5432/imf?sslmode=disable")
	}
	return dsn
}

func newTestPool(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgx.NewPool(t.Context(), dsn)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}
