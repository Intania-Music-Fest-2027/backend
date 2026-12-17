package apptest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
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

const FrontendURL = "http://frontend.test"

type Server struct {
	URL    string
	Client *http.Client
	Pool   *pgxpool.Pool
	OIDC   *FakeOIDC
}

type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

type Option func(*app.Deps, *config.Config)

type fixedClock time.Time

func (c fixedClock) Now() time.Time {
	return time.Time(c)
}

func WithNow(now time.Time) Option {
	return func(d *app.Deps, _ *config.Config) {
		d.Clock = fixedClock(now)
	}
}

func WithEnv(env string) Option {
	return func(_ *app.Deps, cfg *config.Config) {
		cfg.Env = env
	}
}

func WithGoogleRedirectURL(u string) Option {
	return func(_ *app.Deps, cfg *config.Config) {
		cfg.GoogleRedirectURL = u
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

	cfg := config.Config{
		Env:           config.EnvDev,
		DatabaseURL:   dsn,
		FrontendURL:   FrontendURL,
		SessionSecret: "test-session-secret-at-least-32-bytes",
	}
	oidc := newFakeOIDC()
	deps := app.Deps{Pool: pool, Logger: slog.New(slog.DiscardHandler), Clock: clock.System{}, OIDC: oidc}
	for _, opt := range opts {
		opt(&deps, &cfg)
	}
	srv := httptest.NewServer(app.New(cfg, deps))
	t.Cleanup(srv.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return &Server{URL: srv.URL, Client: client, Pool: pool, OIDC: oidc}
}

func (s *Server) Do(t testing.TB, method, path string, body any) *Response {
	t.Helper()
	return s.DoWithHeader(t, method, path, body, nil)
}

func (s *Server) DoWithHeader(t testing.TB, method, path string, body any, header http.Header) *Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encode body: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, s.URL+path, reader)
	if err != nil {
		t.Fatalf("new request %s %s: %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return &Response{StatusCode: resp.StatusCode, Header: resp.Header, Body: b}
}

func (r *Response) Cookie(name string) *http.Cookie {
	for _, c := range (&http.Response{Header: r.Header}).Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func (r *Response) Code(t testing.TB) string {
	t.Helper()
	var p struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(r.Body, &p); err != nil {
		t.Fatalf("decode problem %s: %v", r.Body, err)
	}
	return p.Code
}
