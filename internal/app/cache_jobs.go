package app

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"zelior/internal/monitor"
	"zelior/internal/system"
	"zelior/migrations"
)

func startCacheJobs(ctx context.Context, log *slog.Logger, cacheSync system.CacheSync, checkMigrations, pingRedis func(context.Context) error, status *monitor.CacheJobs) func() {
	ctx, cancel := context.WithCancel(ctx)
	var jobs sync.WaitGroup
	jobs.Go(func() {
		cacheSync.Run(ctx, log, func(ctx context.Context) error {
			if err := checkMigrations(ctx); err != nil {
				return err
			}
			return pingRedis(ctx)
		}, func(startedAt time.Time, ready bool, err error) {
			switch {
			case !ready:
				status.Sync.Record(startedAt, monitor.JobSkipped)
			case err != nil:
				status.Sync.Record(startedAt, monitor.JobFailed)
			default:
				status.Sync.Record(startedAt, monitor.JobSucceeded)
			}
		})
	})
	jobs.Go(func() {
		startedAt := time.Now()
		result := warmCache(ctx, log, cacheSync, checkMigrations, pingRedis)
		if ctx.Err() == nil {
			status.Warmup.Record(startedAt, result)
		}
	})
	return func() {
		cancel()
		jobs.Wait()
	}
}

func warmCache(ctx context.Context, log *slog.Logger, cacheSync system.CacheSync, checkMigrations, pingRedis func(context.Context) error) monitor.JobStatus {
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
	probe, stopProbe := context.WithTimeout(ctx, time.Second)
	err := pingRedis(probe)
	stopProbe()
	if err != nil {
		log.Warn("business cache warmup skipped", "dependency", "redis", "error", err)
		return monitor.JobSkipped
	}
	warmDictionary := make(chan error, 1)
	go func() { warmDictionary <- cacheSync.Dictionaries.Warm(ctx) }()
	parameterErr := cacheSync.Parameters.Warm(ctx)
	dictionaryErr := <-warmDictionary
	if parameterErr != nil {
		log.Warn("business cache warmup incomplete", "namespace", "parameter")
	}
	if dictionaryErr != nil {
		log.Warn("business cache warmup incomplete", "namespace", "dict")
	}
	if parameterErr != nil || dictionaryErr != nil {
		return monitor.JobFailed
	}
	return monitor.JobSucceeded
}
