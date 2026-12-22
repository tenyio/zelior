package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"zelior/internal/monitor"
	"zelior/internal/system"
	"zelior/migrations"
)

func startCacheWarmup(ctx context.Context, log *slog.Logger, settings system.SettingsService, parameters system.Parameters, dictionaries system.Dictionaries, checkMigrations func(context.Context) error, status *monitor.CacheJobs) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		startedAt := time.Now()
		result := warmCache(ctx, log, settings, parameters, dictionaries, checkMigrations)
		if ctx.Err() == nil {
			status.Warmup.Record(startedAt, result)
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

func warmCache(ctx context.Context, log *slog.Logger, settings system.SettingsService, parameters system.Parameters, dictionaries system.Dictionaries, checkMigrations func(context.Context) error) monitor.JobStatus {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := checkMigrations(ctx); err != nil {
		if errors.Is(err, migrations.ErrPending) {
			log.Warn("business cache warmup skipped", "reason", "database migrations are pending")
		} else {
			log.Warn("business cache warmup skipped", "dependency", "database", "error", err)
		}
		return monitor.JobSkipped
	}
	warmDictionary := make(chan error, 1)
	go func() { warmDictionary <- dictionaries.Warm(ctx) }()
	settingsErr := settings.Warm(ctx)
	parameterErr := parameters.Warm(ctx)
	dictionaryErr := <-warmDictionary
	if settingsErr != nil {
		log.Warn("business cache warmup incomplete", "namespace", "settings")
	}
	if parameterErr != nil {
		log.Warn("business cache warmup incomplete", "namespace", "parameter")
	}
	if dictionaryErr != nil {
		log.Warn("business cache warmup incomplete", "namespace", "dict")
	}
	if settingsErr != nil || parameterErr != nil || dictionaryErr != nil {
		return monitor.JobFailed
	}
	return monitor.JobSucceeded
}
