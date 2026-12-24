package config

import (
	"slices"
	"testing"
)

func TestLoad(t *testing.T) {
	const db = "postgres://u:p@localhost/db"
	tests := []struct {
		name    string
		env     map[string]string
		wantErr bool
		origins []string
	}{
		{name: "defaults", env: map[string]string{"DATABASE_URL": db}},
		{name: "origins are trimmed and split", env: map[string]string{"DATABASE_URL": db, "WEB_ORIGINS": " https://a.example , http://localhost:8081,"}, origins: []string{"https://a.example", "http://localhost:8081"}},
		{name: "missing database", env: map[string]string{}, wantErr: true},
		{name: "unknown env", env: map[string]string{"DATABASE_URL": db, "APP_ENV": "prod"}, wantErr: true},
		{name: "bad pool size", env: map[string]string{"DATABASE_URL": db, "DATABASE_MAX_OPEN_CONNS": "0"}, wantErr: true},
		{name: "wildcard origin", env: map[string]string{"DATABASE_URL": db, "WEB_ORIGINS": "*"}, wantErr: true},
		{name: "origin with trailing slash", env: map[string]string{"DATABASE_URL": db, "WEB_ORIGINS": "https://a.example/"}, wantErr: true},
		{name: "production without origins", env: map[string]string{"DATABASE_URL": db, "APP_ENV": "production"}, wantErr: true},
	}

	production := func(change map[string]string) map[string]string {
		env := map[string]string{
			"APP_ENV": "production", "DATABASE_URL": db, "WEB_ORIGINS": "https://a.example",
			"TRUSTED_PROXIES": "172.18.0.0/16", "JWT_ACCESS_SECRET": "0123456789abcdef0123456789abcdef",
			"ADMIN_EMAIL": "admin@example.com", "WEB_BASE_URL": "https://a.example",
			"SMTP_HOST": "smtp.example.com", "SMTP_PORT": "587", "SMTP_USERNAME": "u", "SMTP_PASSWORD": "p",
			"SMTP_FROM": "ARTA <arta@example.com>",
		}
		for key, value := range change {
			env[key] = value
		}
		return env
	}
	type test = struct {
		name    string
		env     map[string]string
		wantErr bool
		origins []string
	}
	tests = append(tests, test{name: "complete production", env: production(nil), origins: []string{"https://a.example"}})
	for _, key := range []string{"TRUSTED_PROXIES", "JWT_ACCESS_SECRET", "ADMIN_EMAIL", "WEB_BASE_URL", "SMTP_HOST", "SMTP_USERNAME", "SMTP_PASSWORD", "SMTP_FROM"} {
		tests = append(tests, test{name: "production without " + key, env: production(map[string]string{key: ""}), wantErr: true})
	}
	for key, bad := range map[string]string{
		"TRUSTED_PROXIES": "0.0.0.0/0", "JWT_ACCESS_SECRET": "short", "JWT_ACCESS_TTL": "0s", "JWT_REFRESH_TTL": "30",
		"WEB_BASE_URL": "a.example", "REGISTRATION_EMAILS_PER_DAY": "-1", "SMTP_PORT": "x", "SMTP_FROM": "ARTA",
		"AI_BASE_URL": "http://ai.example", "AI_MAX_PRICE_PROMPT": "NaN", "AI_MAX_PRICE_COMPLETION": "0",
		"AI_GLOBAL_MONTHLY_BUDGET_USD": "-5", "AI_USER_DAILY_MESSAGES": "0",
	} {
		tests = append(tests, test{name: "bad " + key, env: production(map[string]string{key: bad}), wantErr: true})
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(func(key string) string { return tt.env[key] })
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !slices.Equal(cfg.WebOrigins, tt.origins) {
				t.Fatalf("origins = %v, want %v", cfg.WebOrigins, tt.origins)
			}
		})
	}
}
