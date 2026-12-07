package app_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Intania-Music-Fest-2027/backend/internal/app"
	"github.com/Intania-Music-Fest-2027/backend/internal/platform/config"
	"github.com/Intania-Music-Fest-2027/backend/internal/platform/pgx"
	"github.com/Intania-Music-Fest-2027/backend/internal/testkit"
)

func get(t *testing.T, c *http.Client, url string) (int, http.Header, []byte) {
	t.Helper()
	resp, err := c.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, resp.Header, body
}

func TestHealthz(t *testing.T) {
	t.Parallel()
	s := testkit.NewServer(t)
	status, _, body := get(t, s.Client, s.URL+"/healthz")
	if status != http.StatusOK {
		t.Fatalf("status %d, body %s", status, body)
	}
}

func TestReadyz_OK(t *testing.T) {
	t.Parallel()
	s := testkit.NewServer(t)
	status, _, body := get(t, s.Client, s.URL+"/readyz")
	if status != http.StatusOK {
		t.Fatalf("status %d, body %s", status, body)
	}
}

func TestReadyz_DatabaseDown(t *testing.T) {
	t.Parallel()
	pool, err := pgx.NewPool(context.Background(), testkit.DB(t))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(app.New(config.Config{Env: config.EnvDev}, app.Deps{
		Pool: pool, Logger: slog.New(slog.DiscardHandler),
	}))
	t.Cleanup(srv.Close)

	pool.Close()

	status, header, body := get(t, srv.Client(), srv.URL+"/readyz")
	if status != http.StatusServiceUnavailable {
		t.Fatalf("status %d, body %s", status, body)
	}
	if ct := header.Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("content type %q", ct)
	}
	var p struct{ Code string }
	if err := json.Unmarshal(body, &p); err != nil || p.Code != "not_ready" {
		t.Errorf("want code not_ready, got %q (err %v)", p.Code, err)
	}
}

func TestUnknownRoute_IsProblemJSON(t *testing.T) {
	t.Parallel()
	s := testkit.NewServer(t)
	status, header, body := get(t, s.Client, s.URL+"/api/v1/nope")
	if status != http.StatusNotFound {
		t.Fatalf("status %d, body %s", status, body)
	}
	if ct := header.Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("content type %q", ct)
	}
	var p struct{ Code string }
	if err := json.Unmarshal(body, &p); err != nil || p.Code != "not_found" {
		t.Errorf("want code not_found, got %q (err %v)", p.Code, err)
	}
}

func TestDocs_OnlyInDev(t *testing.T) {
	t.Parallel()
	deps := app.Deps{Logger: slog.New(slog.DiscardHandler)}
	for _, tt := range []struct {
		env  string
		want int
	}{
		{config.EnvDev, http.StatusOK},
		{config.EnvProd, http.StatusNotFound},
	} {
		t.Run(tt.env, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(app.New(config.Config{Env: tt.env}, deps))
			t.Cleanup(srv.Close)
			for _, path := range []string{"/docs", "/openapi.json"} {
				if status, _, _ := get(t, srv.Client(), srv.URL+path); status != tt.want {
					t.Errorf("%s in %s: status %d, want %d", path, tt.env, status, tt.want)
				}
			}
		})
	}
}
