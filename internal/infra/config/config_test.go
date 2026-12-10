package config_test

import (
	"strings"
	"testing"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/config"
)

func TestLoadFrom_Defaults(t *testing.T) {
	t.Parallel()
	cfg, err := config.LoadFrom(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Env != "dev" || cfg.Port != 8080 || len(cfg.CORSOrigins) != 0 || cfg.IsProd() || cfg.FrontendURL != "http://localhost:3000" {
		t.Errorf("wrong defaults: %+v", cfg)
	}
}

func TestLoadFrom_MissingDatabaseURL(t *testing.T) {
	t.Parallel()
	_, err := config.LoadFrom(env(nil))
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Errorf("want an error naming DATABASE_URL, got %v", err)
	}
}

func TestLoadFrom_Invalid(t *testing.T) {
	t.Parallel()
	_, err := config.LoadFrom(env(map[string]string{
		"APP_ENV":      "staging",
		"PORT":         "abc",
		"DATABASE_URL": "postgres://x",
	}))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"APP_ENV", "PORT"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error should mention %s: %v", want, err)
		}
	}
}

func TestLoadFrom_FrontendURL(t *testing.T) {
	t.Parallel()
	cfg, err := config.LoadFrom(env(map[string]string{
		"DATABASE_URL": "postgres://x",
		"FRONTEND_URL": "https://imf.example/",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.FrontendURL != "https://imf.example" {
		t.Errorf("FrontendURL = %q, want the trailing slash trimmed", cfg.FrontendURL)
	}
}

func TestLoadFrom_FrontendURLErrors(t *testing.T) {
	t.Parallel()
	cases := map[string]map[string]string{
		"missing in prod": {"APP_ENV": "prod", "DATABASE_URL": "postgres://x"},
		"not a web URL":   {"DATABASE_URL": "postgres://x", "FRONTEND_URL": "imf.example"},
		"has a query":     {"DATABASE_URL": "postgres://x", "FRONTEND_URL": "https://imf.example/?a=1"},
		"has a fragment":  {"DATABASE_URL": "postgres://x", "FRONTEND_URL": "https://imf.example/#top"},
	}
	for name, vars := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := config.LoadFrom(env(vars))
			if err == nil || !strings.Contains(err.Error(), "FRONTEND_URL") {
				t.Errorf("want an error naming FRONTEND_URL, got %v", err)
			}
		})
	}
}

func TestLoadFrom_AuthDevDefaults(t *testing.T) {
	t.Parallel()
	cfg, err := config.LoadFrom(env(map[string]string{"DATABASE_URL": "postgres://x", "PORT": "9000"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.SessionSecret) < 32 {
		t.Errorf("dev SessionSecret %q is shorter than 32", cfg.SessionSecret)
	}
	if cfg.GoogleRedirectURL != "http://localhost:9000/api/v1/auth/callback/google" {
		t.Errorf("GoogleRedirectURL = %q", cfg.GoogleRedirectURL)
	}
}

func TestLoadFrom_AuthProdRequired(t *testing.T) {
	t.Parallel()
	_, err := config.LoadFrom(env(map[string]string{
		"APP_ENV":      "prod",
		"DATABASE_URL": "postgres://x",
		"FRONTEND_URL": "https://imf.example",
	}))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"SESSION_SECRET", "GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "GOOGLE_REDIRECT_URL"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error should mention %s: %v", want, err)
		}
	}
}

func TestLoadFrom_ShortSessionSecret(t *testing.T) {
	t.Parallel()
	_, err := config.LoadFrom(env(map[string]string{"DATABASE_URL": "postgres://x", "SESSION_SECRET": "short"}))
	if err == nil || !strings.Contains(err.Error(), "SESSION_SECRET") {
		t.Errorf("want an error naming SESSION_SECRET, got %v", err)
	}
}

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}
