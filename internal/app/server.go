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
	"zelior/internal/core/cache"
	"zelior/internal/httpapi"
	"zelior/internal/mail"
	"zelior/internal/monitor"
	"zelior/internal/openplatform"
	"zelior/internal/system"
	"zelior/internal/verification"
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
	// Do not expose retired sensitive data through generic parameter reads
	// before the database has been upgraded.
	if err := checkMigrations(ctx); err != nil {
		return fmt.Errorf("check database migrations before serving (run zelior migrate): %w", err)
	}
	pingRedis := func(ctx context.Context) error { return client.Ping(ctx).Err() }
	if cfg.Cache.Backend == "redis" {
		probe, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := pingRedis(probe)
		cancel()
		if err != nil {
			return fmt.Errorf("initialize business cache: %w", err)
		}
	}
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
	status := monitor.Monitor{
		Version: version, StartedAt: startedAt, DB: sqlDB, RedisPing: pingRedis,
		CacheJobs:          cacheJobs,
		ReadCleanupResults: jobs.CleanupResults,
	}
	serviceContext, stopServices := context.WithCancel(ctx)
	defer stopServices()
	services := newServices(serviceContext, log, cfg, db, client, status)
	log.Info("business cache initialized", "backend", cfg.Cache.Backend)
	services.Storage = system.NewObjectStore(cfg.Attachments.Dir)
	if err = services.Storage.ConfigureCredentials(services.Auth.Key); err != nil {
		return err
	}
	services.Users.Development = cfg.IsDevelopment()
	services.Users.Mail, err = mail.New(mail.SMTP{
		Address: os.Getenv("ZELIOR_SMTP_ADDR"), From: os.Getenv("ZELIOR_SMTP_FROM"),
		Username: os.Getenv("ZELIOR_SMTP_USERNAME"), Password: os.Getenv("ZELIOR_SMTP_PASSWORD"),
		Mode: os.Getenv("ZELIOR_SMTP_MODE"),
	}, cfg.IsDevelopment())
	if err != nil {
		return err
	}
	services.Users.Codes = verification.Service{Redis: client, Prefix: cfg.Redis.Prefix, Secret: services.Auth.Key}
	jobs.Stats = services.Users.Stats
	services.Jobs = jobs
	services.OpenRegistry = openplatform.Registry{DB: db, Development: cfg.IsDevelopment()}
	if cfg.OpenPlatform.Issuer != "" {
		services.OpenProvider, err = openplatform.NewProvider(services.OpenRegistry, client, cfg.Redis.Prefix,
			cfg.OpenPlatform.Issuer, cfg.OpenPlatform.SigningKeyFile, cfg.OpenPlatform.PreviousPublicKeyFile)
		if err != nil {
			return err
		}
	}
	router, err := httpapi.NewRouter(log, httpapi.RouterOptions{
		PublicOrigin: cfg.HTTP.PublicOrigin, TrustedProxies: cfg.HTTP.TrustedProxies,
		CheckReady: ready, SwaggerEnabled: cfg.IsDevelopment(), Frontend: frontend,
	}, services)
	if err != nil {
		return err
	}

	go (system.Content{DB: db, Storage: services.Storage}).RunCleanup(serviceContext, func(err error) {
		if err == system.ErrS3Connection {
			log.Warn("legacy S3 cleanup paused: missing original bucket connection; see docs/content.md")
			return
		}
		log.Warn("attachment cleanup deferred")
	})
	go services.Auth.ListenAccessChanges(serviceContext)
	go monitor.LogCacheStats(serviceContext, log, map[string]func() cache.Stats{
		"dict": services.Dictionaries.CacheStats, "parameter": services.Parameters.CacheStats,
		"theme-config": services.Settings.ThemeCacheStats, "settings": services.Settings.SettingsCacheStats,
	})
	stopWarmup := startCacheWarmup(ctx, log, services.Settings, services.Parameters, services.Dictionaries, checkMigrations, cacheJobs)
	defer stopWarmup()
	stopScheduledJobs := startScheduledJobs(ctx, log, jobs, checkMigrations)
	defer stopScheduledJobs()
	if services.OpenProvider != nil {
		stopOpenCleanup := startOpenCleanup(ctx, log, services.OpenProvider)
		defer stopOpenCleanup()
	}
	return serve(ctx, log, cfg.HTTP.Address, router)
}

func startOpenCleanup(ctx context.Context, log *slog.Logger, provider *openplatform.Provider) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				sweep, stop := context.WithTimeout(ctx, 5*time.Second)
				err := provider.Cleanup(sweep)
				stop()
				if err != nil && ctx.Err() == nil {
					log.Warn("open platform credential cleanup failed")
				}
			}
		}
	}()
	return func() { cancel(); <-done }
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
