// Package app assembles Zelior's dependencies and owns the application lifecycle.
package app

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"zelior/internal/config"
	"zelior/internal/serverlog"
)

// Execute runs the selected command and returns the process exit code.
func Execute(args []string, version string) int {
	console := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if len(args) == 1 && args[0] == "healthcheck" {
		return checkLocalReadiness(console)
	}
	migrate := len(args) == 1 && args[0] == "migrate"
	serve := len(args) == 1 && args[0] == "serve"
	if len(args) != 0 && !migrate && !serve {
		console.Error("zelior stopped", "error", "usage: zelior [migrate|serve|healthcheck]")
		return 1
	}
	cfg, err := config.Load(migrate)
	if err != nil {
		console.Error("zelior stopped", "error", err)
		return 1
	}
	log, closeLogs, err := serverlog.Open("logs", cfg.Log.RetentionDays)
	if err != nil {
		console.Error("zelior stopped", "error", err)
		return 1
	}
	defer func() {
		if err := closeLogs(); err != nil {
			console.Error("close log files", "error", err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if migrate || serve {
		err = runMigrations(ctx, log, cfg)
	}
	if err == nil && !migrate {
		err = runServer(ctx, log, cfg, version)
	}
	if err != nil {
		log.Error("zelior stopped", "error", err)
		return 1
	}
	return 0
}

func checkLocalReadiness(log *slog.Logger) int {
	client := http.Client{
		Timeout: 1500 * time.Millisecond,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	response, err := client.Get("http://127.0.0.1:8090/health/ready")
	if err != nil {
		log.Error("readiness probe failed", "error", err)
		return 1
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		log.Error("readiness probe failed", "status", response.StatusCode)
		return 1
	}
	return 0
}
