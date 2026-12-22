package app

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"zelior/internal/auth"
	"zelior/internal/config"
	"zelior/internal/core/cache"
	"zelior/internal/httpapi"
	"zelior/internal/monitor"
	"zelior/internal/requestlog"
	"zelior/internal/system"
)

func openDatabase(url string) (*gorm.DB, *sql.DB, error) {
	db, err := gorm.Open(postgres.Open(url), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               requestlog.DatabaseLogger(),
	})
	if err != nil {
		return nil, nil, errors.New("initialize PostgreSQL driver")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, nil, err
	}
	return db, sqlDB, nil
}

func newRedisClient(cfg config.Config) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:                  cfg.Redis.Address,
		Password:              cfg.Redis.Password,
		DB:                    cfg.Redis.DB,
		ContextTimeoutEnabled: true,
	})
}

func newServices(ctx context.Context, log *slog.Logger, cfg config.Config, db *gorm.DB, client *redis.Client, status monitor.Monitor) httpapi.Services {
	var backend cache.Backend
	if cfg.Cache.Backend == "redis" {
		backend = cache.Backend{Redis: client, Prefix: cfg.Redis.Prefix, Log: log}
	}
	settings := system.NewSettingsService(ctx, db, backend)
	return httpapi.Services{
		Auth: &auth.Service{
			DB: db, Redis: client, Key: []byte(cfg.Auth.JWTSecret), Prefix: cfg.Redis.Prefix,
			Idle: cfg.SessionIdle, Lifetime: cfg.SessionLifetime,
		},
		LoginLimiter: auth.LoginLimiter{
			Redis: client, Prefix: cfg.Redis.Prefix, Window: cfg.LoginWindow,
			AccountLimit: cfg.Auth.LoginAccountLimit, IPLimit: cfg.Auth.LoginIPLimit,
		},
		APILimiter: auth.APILimiter{
			Redis: client, Prefix: cfg.Redis.Prefix, Window: cfg.APIWindow,
			IPLimit: cfg.RateLimit.IPLimit, UserRouteLimit: cfg.RateLimit.UserRouteLimit,
		},
		Users: system.Users{DB: db, Stats: backend},
		Roles: system.Roles{DB: db},

		Settings:      settings,
		Parameters:    system.NewParameters(ctx, db, backend),
		Dictionaries:  system.NewDictionaries(ctx, db, backend),
		OperationLogs: system.OperationLogs{DB: db},
		LoginLogs:     system.LoginLogs{DB: db},
		Monitor:       status,
	}
}
