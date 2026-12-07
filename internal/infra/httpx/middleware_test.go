package httpx_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/httpx"
)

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
