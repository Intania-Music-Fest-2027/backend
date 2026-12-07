package config_test

import (
	"strings"
	"testing"

	"github.com/Intania-Music-Fest-2027/backend/internal/platform/config"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadFrom_Defaults(t *testing.T) {
	t.Parallel()
	cfg, err := config.LoadFrom(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Env != "dev" || cfg.Port != 8080 || len(cfg.CORSOrigins) != 0 || cfg.IsProd() {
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
