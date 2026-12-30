// Command server runs the board game organiser.
//
// Usage:
//
//	server [serve]      start the HTTP server (default)
//	server healthcheck  exit 0 if the local server answers /healthz with 200
//	server backup PATH  write a copy of the database (DB_PATH) to PATH, and of the
//	                    downloaded game pictures to PATH-images
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/pabsi/simple-board-game-organiser/internal/api"
	"github.com/pabsi/simple-board-game-organiser/internal/config"
	"github.com/pabsi/simple-board-game-organiser/internal/db"
	"github.com/pabsi/simple-board-game-organiser/internal/web"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}

	switch cmd {
	case "serve":
		return serve(cfg)
	case "healthcheck":
		return healthcheck(cfg)
	case "backup":
		if len(args) != 2 {
			return errors.New("usage: backup PATH")
		}
		return backup(cfg, args[1])
	default:
		return fmt.Errorf("unknown command %q (want: serve, healthcheck, backup)", cmd)
	}
}

func serve(cfg config.Config) error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dist, err := web.Dist()
	if err != nil {
		return fmt.Errorf("load embedded frontend: %w", err)
	}

	conn, err := db.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer conn.Close()
	slog.Info("database ready", "path", cfg.DBPath)

	if err := os.MkdirAll(imagesDir(cfg), 0o755); err != nil {
		return fmt.Errorf("create images directory: %w", err)
	}
	handler, err := api.NewHandler(conn, web.SPAHandler(dist), imagesDir(cfg), cfg.FlareSolverrURL, cfg.AdminPassword)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              net.JoinHostPort("", cfg.Port),
		Handler:           logRequests(handler),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		// SIGTERM cancels requests still running, so a picture fetch (up to 90 s) stops within
		// the 10 s shutdown; database writes run in transactions, so a cancelled one leaves nothing half-written.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("server listening", "addr", srv.Addr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func healthcheck(cfg config.Config) error {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort("127.0.0.1", cfg.Port) + "/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz returned %d", resp.StatusCode)
	}
	return nil
}

func backup(cfg config.Config, path string) error {
	ctx := context.Background()
	conn, err := db.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := db.Backup(ctx, conn, path); err != nil {
		return err
	}
	fmt.Println("backup written to", path)
	if _, err := os.Stat(imagesDir(cfg)); errors.Is(err, os.ErrNotExist) {
		return nil // no pictures downloaded yet
	}
	if err := os.CopyFS(path+"-images", os.DirFS(imagesDir(cfg))); err != nil {
		return fmt.Errorf("back up game pictures: %w", err)
	}
	fmt.Println("game pictures written to", path+"-images")
	return nil
}

// imagesDir holds the downloaded game pictures, next to the database (in Docker, the /data volume).
func imagesDir(cfg config.Config) string { return filepath.Join(filepath.Dir(cfg.DBPath), "images") }

// statusRecorder captures the response status for request logging.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		level := slog.LevelInfo
		if r.URL.Path == "/healthz" {
			level = slog.LevelDebug // polled by the container healthcheck
		}
		slog.Log(r.Context(), level, "request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}
