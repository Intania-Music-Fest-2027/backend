package app_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
)

func TestMe_DatabaseHangEndsWithInternalErrorInsideTimeout(t *testing.T) {
	t.Parallel()
	const email = "timeout@gmail.com"
	s := apptest.NewServer(t)
	s.SeedUser(t, email)
	s.LoginAs(t, email)
	lockUsers(t, s.Pool)

	client := &http.Client{Jar: s.Client.Jar, Timeout: 30 * time.Second}
	req, err := http.NewRequest(http.MethodGet, s.URL+"/v1/me", nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET /v1/me gave no response within 30s: %v", err)
	}
	defer resp.Body.Close()
	elapsed := time.Since(start)

	var p struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("status %d, want 500", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("content type %q", ct)
	}
	if p.Code != "INTERNAL_ERROR" {
		t.Errorf("code %q, want INTERNAL_ERROR", p.Code)
	}
	if p.Detail != "The server could not complete the request. Try again later." {
		t.Errorf("detail %q, want the generic server detail", p.Detail)
	}
	if elapsed >= 15*time.Second {
		t.Errorf("request took %v, want the request timeout (10s) to end it", elapsed)
	}
}

func lockUsers(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	if _, err := tx.Exec(ctx, "LOCK TABLE users IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatalf("lock users: %v", err)
	}
}
