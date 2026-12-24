// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
)

// Config holds the runtime configuration of the server.
type Config struct {
	// Port is the TCP port the HTTP server listens on (env PORT, default 8080).
	Port string
	// DBPath is the SQLite database file (env DB_PATH, default /data/app.db).
	DBPath string
	// FlareSolverrURL is the FlareSolverr used to read BoardGameGeek pages
	// (env FLARESOLVERR_URL, e.g. http://192.168.1.3:8191). The admin settings can override it.
	FlareSolverrURL string
	// AdminPassword (env ADMIN_PASSWORD) protects the admin page; when empty it is set in the app.
	AdminPassword string
	// LogLevel is the minimum log level (env LOG_LEVEL: debug, info, warn, error; default info).
	LogLevel slog.Level
}

// Load reads the configuration from the environment and validates it.
func Load() (Config, error) {
	cfg := Config{
		Port:            getenv("PORT", "8080"),
		DBPath:          getenv("DB_PATH", "/data/app.db"),
		FlareSolverrURL: os.Getenv("FLARESOLVERR_URL"),
		AdminPassword:   os.Getenv("ADMIN_PASSWORD"),
	}
	if u, err := url.Parse(cfg.FlareSolverrURL); cfg.FlareSolverrURL != "" && (err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "") {
		return Config{}, fmt.Errorf("invalid FLARESOLVERR_URL %q: must be an http(s) URL such as http://host:8191", cfg.FlareSolverrURL)
	}

	if p, err := strconv.Atoi(cfg.Port); err != nil || p < 1 || p > 65535 {
		return Config{}, fmt.Errorf("invalid PORT %q: must be an integer between 1 and 65535", cfg.Port)
	}

	level := getenv("LOG_LEVEL", "info")
	if err := cfg.LogLevel.UnmarshalText([]byte(level)); err != nil {
		return Config{}, fmt.Errorf("invalid LOG_LEVEL %q: %w", level, err)
	}

	return cfg, nil
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
