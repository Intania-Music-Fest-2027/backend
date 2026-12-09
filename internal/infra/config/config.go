package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	EnvDev  = "dev"
	EnvProd = "prod"
)

type Config struct {
	Env         string
	Port        int
	DatabaseURL string
	CORSOrigins []string
	FrontendURL string
}

func (c Config) IsProd() bool { return c.Env == EnvProd }

func Load() (Config, error) { return LoadFrom(os.Getenv) }

func LoadFrom(getenv func(string) string) (Config, error) {
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}
	cfg := Config{Env: get("APP_ENV", EnvDev), DatabaseURL: get("DATABASE_URL", "")}
	var problems []error

	if cfg.Env != EnvDev && cfg.Env != EnvProd {
		problems = append(problems, fmt.Errorf("APP_ENV must be %q or %q, got %q", EnvDev, EnvProd, cfg.Env))
	}
	port := get("PORT", "8080")
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		problems = append(problems, fmt.Errorf("PORT must be a number from 1 to 65535, got %q", port))
	}
	cfg.Port = n
	if cfg.DatabaseURL == "" {
		problems = append(problems, errors.New("DATABASE_URL is required"))
	}
	for _, o := range strings.Split(getenv("CORS_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			cfg.CORSOrigins = append(cfg.CORSOrigins, o)
		}
	}

	cfg.FrontendURL = strings.TrimRight(get("FRONTEND_URL", ""), "/")
	switch {
	case cfg.FrontendURL == "" && cfg.Env == EnvProd:
		problems = append(problems, errors.New("FRONTEND_URL is required in prod"))
	case cfg.FrontendURL == "":
		cfg.FrontendURL = "http://localhost:3000"
	default:
		if u, err := url.Parse(cfg.FrontendURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
			problems = append(problems, fmt.Errorf("FRONTEND_URL must be an http or https URL without a query or fragment, got %q", cfg.FrontendURL))
		}
	}

	if len(problems) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(problems...))
	}
	return cfg, nil
}
