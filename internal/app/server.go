package app

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"time"

	"zelior/internal/config"
	"zelior/internal/httpapi"
	"zelior/internal/monitor"
	"zelior/internal/system"
	"zelior/migrations"
)

func runServer(ctx context.Context, log *slog.Logger, cfg config.Config, version string) error {
	startedAt := time.Now()
	var frontend fs.FS
	if cfg.HTTP.FrontendDir != "" {
		root, err := os.OpenRoot(cfg.HTTP.FrontendDir)
		if err != nil {
			return fmt.Errorf("open frontend directory: %w", err)
		}
		defer root.Close()
		frontend = root.FS()
	}
	db, sqlDB, err := openDatabase(cfg.Database.URL)
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	provider, err := newMigrationProvider(sqlDB)
	if err != nil {
		return err
	}
	client := newRedisClient(cfg)
	defer client.Close()

	checkMigrations := func(ctx context.Context) error {
		return migrations.CheckApplied(ctx, sqlDB, provider)
	}
	pingRedis := func(ctx context.Context) error { return client.Ping(ctx).Err() }
	ready := func(ctx context.Context) error {
		if err := checkMigrations(ctx); err != nil {
			return err
		}
		return pingRedis(ctx)
	}

	cacheJobs := &monitor.CacheJobs{}
	jobs := system.Jobs{
		DB: db, LoginRetentionDays: cfg.Audit.LoginRetentionDays, OperationRetentionDays: cfg.Audit.OperationRetentionDays,
	}
	services := newServices(cfg, log, db, client, monitor.Monitor{
		Version: version, StartedAt: startedAt, DB: sqlDB, RedisPing: pingRedis,
		CacheJobs:          cacheJobs,
		ReadCleanupResults: jobs.CleanupResults,
		ReadCacheQueue: func(ctx context.Context) (monitor.CacheQueue, error) {
			return system.ReadCacheQueue(ctx, db)
		},
	})
	services.Jobs = jobs
	router, err := httpapi.NewRouter(log, httpapi.RouterOptions{
		PublicOrigin: cfg.HTTP.PublicOrigin, TrustedProxies: cfg.HTTP.TrustedProxies,
		CheckReady: ready, SwaggerEnabled: cfg.IsDevelopment(), Frontend: frontend,
	}, services)
	if err != nil {
		return err
	}

	stopJobs := startCacheJobs(ctx, log, system.CacheSync{
		Parameters: services.Parameters, Dictionaries: services.Dictionaries,
	}, checkMigrations, pingRedis, cacheJobs)
	defer stopJobs()
	stopScheduledJobs := startScheduledJobs(ctx, log, jobs, checkMigrations)
	defer stopScheduledJobs()
	return serve(ctx, log, cfg.HTTP.Address, router)
}

func serve(ctx context.Context, log *slog.Logger, address string, handler http.Handler) error {
	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	done := make(chan error, 1)
	go func() {
		log.Info("HTTP listening", "address", server.Addr)
		done <- server.ListenAndServe()
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
