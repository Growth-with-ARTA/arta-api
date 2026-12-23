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
