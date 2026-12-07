package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/app"
	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/config"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/pgx"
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

func assertStatusOK(t *testing.T, body []byte) {
	t.Helper()
	var b struct{ Status string }
	if err := json.Unmarshal(body, &b); err != nil || b.Status != "ok" {
		t.Errorf("want status ok, got body %s (err %v)", body, err)
	}
}

func openPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgx.NewPool(context.Background(), apptest.DB(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestHealthz(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	status, _, body := get(t, s.Client, s.URL+"/healthz")
	if status != http.StatusOK {
		t.Fatalf("status %d, body %s", status, body)
	}
	assertStatusOK(t, body)
}

func TestReadyz_OK(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	status, _, body := get(t, s.Client, s.URL+"/readyz")
	if status != http.StatusOK {
		t.Fatalf("status %d, body %s", status, body)
	}
	assertStatusOK(t, body)
}

func TestReadyz_DatabaseDown(t *testing.T) {
	t.Parallel()
	pool, err := pgx.NewPool(context.Background(), apptest.DB(t))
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
	if err := json.Unmarshal(body, &p); err != nil || p.Code != "NOT_READY" {
		t.Errorf("want code NOT_READY, got %q (err %v)", p.Code, err)
	}
}

func TestHealth_ServedInProd(t *testing.T) {
	t.Parallel()
	pool := openPool(t)
	srv := httptest.NewServer(app.New(config.Config{Env: config.EnvProd}, app.Deps{
		Pool: pool, Logger: slog.New(slog.DiscardHandler),
	}))
	t.Cleanup(srv.Close)

	for _, path := range []string{"/healthz", "/readyz"} {
		status, _, body := get(t, srv.Client(), srv.URL+path)
		if status != http.StatusOK {
			t.Errorf("prod %s: status %d, body %s", path, status, body)
			continue
		}
		assertStatusOK(t, body)
	}
}

func TestRequestLogger_HealthRoutesAtDebug(t *testing.T) {
	t.Parallel()
	pool := openPool(t)
	var buf syncBuffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	srv := httptest.NewServer(app.New(config.Config{Env: config.EnvDev}, app.Deps{Pool: pool, Logger: logger}))
	t.Cleanup(srv.Close)

	for _, path := range []string{"/healthz", "/readyz"} {
		get(t, srv.Client(), srv.URL+path)
	}

	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var entry struct {
			Level string `json:"level"`
			Msg   string `json:"msg"`
			Route string `json:"route"`
		}
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("decode log line %q: %v", line, err)
		}
		if entry.Msg != "request" || (entry.Route != "/healthz" && entry.Route != "/readyz") {
			continue
		}
		seen[entry.Route] = true
		if entry.Level != "DEBUG" {
			t.Errorf("route %s logged at %s, want DEBUG", entry.Route, entry.Level)
		}
	}
	for _, route := range []string{"/healthz", "/readyz"} {
		if !seen[route] {
			t.Errorf("no request log line with route %s, log: %s", route, buf.String())
		}
	}
}

func TestOpenAPI_ListsHealthPaths(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	status, _, body := get(t, s.Client, s.URL+"/openapi.json")
	if status != http.StatusOK {
		t.Fatalf("status %d, body %s", status, body)
	}
	var doc struct {
		Paths map[string]struct {
			Get struct {
				Tags      []string                   `json:"tags"`
				Responses map[string]json.RawMessage `json:"responses"`
			} `json:"get"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("decode openapi.json: %v", err)
	}
	for _, path := range []string{"/healthz", "/readyz"} {
		op, ok := doc.Paths[path]
		if !ok {
			t.Errorf("openapi.json has no path %s", path)
			continue
		}
		if !contains(op.Get.Tags, "health") {
			t.Errorf("%s tags %v, want health", path, op.Get.Tags)
		}
	}
	if _, ok := doc.Paths["/readyz"].Get.Responses["503"]; !ok {
		t.Errorf("/readyz has no 503 response in openapi.json")
	}
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func TestUnknownRoute_IsProblemJSON(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	status, header, body := get(t, s.Client, s.URL+"/api/v1/nope")
	if status != http.StatusNotFound {
		t.Fatalf("status %d, body %s", status, body)
	}
	if ct := header.Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("content type %q", ct)
	}
	var p struct{ Code string }
	if err := json.Unmarshal(body, &p); err != nil || p.Code != "NOT_FOUND" {
		t.Errorf("want code NOT_FOUND, got %q (err %v)", p.Code, err)
	}
}

func TestOpenAPI_ProblemCodeEnumListsRegisteredCodes(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	status, _, body := get(t, s.Client, s.URL+"/openapi.json")
	if status != http.StatusOK {
		t.Fatalf("status %d, body %s", status, body)
	}
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]struct {
					Enum []string `json:"enum"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("decode openapi.json: %v", err)
	}
	problem, ok := doc.Components.Schemas["Problem"]
	if !ok {
		t.Fatalf("openapi.json has no Problem schema")
	}
	enum := problem.Properties["code"].Enum
	if !contains(enum, "NOT_READY") || !contains(enum, "NOT_FOUND") {
		t.Errorf("code enum %v, want NOT_READY and NOT_FOUND", enum)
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
