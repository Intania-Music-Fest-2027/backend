package httpx_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/httpx"
)

func TestTimeout_SetsDeadlineAndCancelsAfterHandler(t *testing.T) {
	t.Parallel()
	const d = 3 * time.Second
	var handlerCtx context.Context
	h := httpx.Timeout(d, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCtx = r.Context()
		deadline, ok := r.Context().Deadline()
		if !ok {
			t.Error("handler context has no deadline")
		}
		if until := time.Until(deadline); until < d-2*time.Second || until > d {
			t.Errorf("deadline in %v, want about %v", until, d)
		}
		if err := r.Context().Err(); err != nil {
			t.Errorf("context already done inside handler: %v", err)
		}
	}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if err := handlerCtx.Err(); !errors.Is(err, context.Canceled) {
		t.Errorf("context err after handler = %v, want context.Canceled", err)
	}
}

func TestTimeout_PerPathOverride(t *testing.T) {
	t.Parallel()
	const d = 10 * time.Second
	const longer = 20 * time.Second
	h := httpx.Timeout(d, map[string]time.Duration{"/slow": longer})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		deadline, ok := r.Context().Deadline()
		if !ok {
			t.Fatalf("%s: no deadline", r.URL.Path)
		}
		want := d
		if r.URL.Path == "/slow" {
			want = longer
		}
		if until := time.Until(deadline); until < want-2*time.Second || until > want {
			t.Errorf("%s: deadline in %v, want about %v", r.URL.Path, until, want)
		}
	}))

	for _, path := range []string{"/slow", "/fast"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}
}

func TestRecoverer_PanicBecomesGenericProblem(t *testing.T) {
	t.Parallel()
	r := chi.NewRouter()
	r.Use(httpx.Recoverer(slog.New(slog.NewJSONHandler(io.Discard, nil))))
	r.Get("/boom", func(http.ResponseWriter, *http.Request) {
		panic("secret panic value")
	})
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	resp, err := srv.Client().Get(srv.URL + "/boom")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status %d, body %s", resp.StatusCode, raw)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("content type %q", ct)
	}
	var p struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	if p.Code != "INTERNAL_ERROR" {
		t.Errorf("code %q, want INTERNAL_ERROR", p.Code)
	}
	if p.Detail != "The server could not complete the request. Try again later." {
		t.Errorf("detail %q, want the generic server detail", p.Detail)
	}
	if strings.Contains(string(raw), "secret") {
		t.Errorf("body leaks the panic value: %s", raw)
	}
}
