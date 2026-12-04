package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"zelior/internal/system"
	"zelior/migrations"
)

func startScheduledJobs(ctx context.Context, log *slog.Logger, jobs system.Jobs, checkMigrations func(context.Context) error) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		ready := false
		for ctx.Err() == nil {
			if !ready {
				probe, stop := context.WithTimeout(ctx, time.Second)
				err := checkMigrations(probe)
				stop()
				ready = err == nil
				if err != nil && !errors.Is(err, migrations.ErrPending) && ctx.Err() == nil {
					log.Warn("scheduled jobs waiting for database", "error", err)
				}
			}
			if ready {
				for range 10 {
					run, stop := context.WithTimeout(ctx, 10*time.Second)
					ran, err := jobs.RunNext(run)
					stop()
					if err != nil && ctx.Err() == nil {
						log.Warn("scheduled job failed", "error", err)
					}
					if !ran || ctx.Err() != nil {
						break
					}
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
