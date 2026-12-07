package apptest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Intania-Music-Fest-2027/backend/db"
)

const envName = "DATABASE_URL"

func DB(t testing.TB) string {
	t.Helper()
	base := os.Getenv(envName)
	if base == "" {
		t.Fatalf("%s is not set. Run `make test`, or start the database with `make db-up` and set %s, for example postgres://imf:imf@localhost:5432/imf?sslmode=disable", envName, envName)
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("%s is not a valid URL: %v", envName, err)
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
	default:
		t.Fatalf("refusing to run tests on non-local database host %q. Point %s at your local Postgres", u.Hostname(), envName)
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connect to %s: %v", envName, err)
	}
	t.Cleanup(func() { _ = admin.Close(context.Background()) })

	name := fmt.Sprintf("test_%x", rand.Uint64())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create test database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop test database %s: %v", name, err)
		}
	})

	u.Path = "/" + name
	if err := migrate(ctx, u.String()); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}
	return u.String()
}

func migrate(ctx context.Context, dsn string) error {
	migrations, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		return err
	}
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer conn.Close()

	p, err := goose.NewProvider(goose.DialectPostgres, conn, migrations)
	if errors.Is(err, goose.ErrNoMigrations) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = p.Up(ctx)
	return err
}
