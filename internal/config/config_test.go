package config

import (
	"log/slog"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("DB_PATH", "")
	t.Setenv("LOG_LEVEL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != "8080" {
		t.Errorf("Port = %q, want 8080", cfg.Port)
	}
	if cfg.DBPath != "/data/app.db" {
		t.Errorf("DBPath = %q, want /data/app.db", cfg.DBPath)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, want INFO", cfg.LogLevel)
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("PORT", "9090")
	t.Setenv("DB_PATH", "/tmp/x.db")
	t.Setenv("LOG_LEVEL", "debug")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != "9090" {
		t.Errorf("Port = %q, want 9090", cfg.Port)
	}
	if cfg.DBPath != "/tmp/x.db" {
		t.Errorf("DBPath = %q, want /tmp/x.db", cfg.DBPath)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %v, want DEBUG", cfg.LogLevel)
	}
}

func TestLoadFlareSolverrURL(t *testing.T) {
	t.Setenv("FLARESOLVERR_URL", "http://192.168.1.3:8191")
	if cfg, err := Load(); err != nil || cfg.FlareSolverrURL != "http://192.168.1.3:8191" {
		t.Fatalf("Load() = %q, %v", cfg.FlareSolverrURL, err)
	}
	t.Setenv("FLARESOLVERR_URL", "192.168.1.3:8191") // no scheme
	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want error for a URL without scheme")
	}
}

func TestLoadInvalid(t *testing.T) {
	tests := []struct{ name, port, level string }{
		{"non-numeric port", "abc", "info"},
		{"port zero", "0", "info"},
		{"port too large", "70000", "info"},
		{"unknown level", "8080", "verbose"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PORT", tt.port)
			t.Setenv("LOG_LEVEL", tt.level)
			if _, err := Load(); err == nil {
				t.Errorf("Load() error = nil, want error")
			}
		})
	}
}
