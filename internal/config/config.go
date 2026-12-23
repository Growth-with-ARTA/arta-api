// Package config reads the process configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Config holds the settings the API needs today. Add fields together with the
// feature that reads them.
type Config struct {
	Env          string
	Port         string
	DatabaseURL  string
	MaxOpenConns int
	WebOrigins   []string
}

// Production reports whether APP_ENV is "production".
func (c Config) Production() bool { return c.Env == "production" }

// Load builds a Config from getenv (normally os.Getenv).
func Load(getenv func(string) string) (Config, error) {
	get := func(key, fallback string) string {
		if value := strings.TrimSpace(getenv(key)); value != "" {
			return value
		}
		return fallback
	}

	cfg := Config{
		Env:         get("APP_ENV", "development"),
		Port:        get("APP_PORT", "8080"),
		DatabaseURL: get("DATABASE_URL", ""),
	}
	if cfg.Env != "development" && cfg.Env != "production" {
		return Config{}, fmt.Errorf("APP_ENV must be development or production, got %q", cfg.Env)
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}

	maxConns, err := strconv.Atoi(get("DATABASE_MAX_OPEN_CONNS", "5"))
	if err != nil || maxConns < 1 {
		return Config{}, errors.New("DATABASE_MAX_OPEN_CONNS must be a positive integer")
	}
	cfg.MaxOpenConns = maxConns

	for _, origin := range strings.Split(get("WEB_ORIGINS", ""), ",") {
		origin = strings.TrimSpace(origin)
		if origin == "" {
			continue
		}
		// Exactly what a browser sends in Origin: scheme://host[:port]. This
		// also rejects "*".
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || origin != u.Scheme+"://"+u.Host {
			return Config{}, fmt.Errorf("WEB_ORIGINS: %q is not an origin like https://example.com", origin)
		}
		cfg.WebOrigins = append(cfg.WebOrigins, origin)
	}
	if cfg.Production() && len(cfg.WebOrigins) == 0 {
		return Config{}, errors.New("WEB_ORIGINS is required in production")
	}

	return cfg, nil
}
