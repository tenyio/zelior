package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pressly/goose/v3"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"zelior/internal/auth"
	"zelior/internal/httpapi"
	"zelior/internal/monitor"
	"zelior/internal/rediskey"
	"zelior/internal/system"
	"zelior/migrations"
	"zelior/web"
)

var version = "dev"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, log, os.Args[1:]); err != nil {
		log.Error("zelior stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger, args []string) error {
	startedAt := time.Now()
	migrate := len(args) == 1 && args[0] == "migrate"
	if len(args) != 0 && !migrate {
		return errors.New("usage: zelior [migrate]")
	}
	dsn := os.Getenv("ZELIOR_DATABASE_URL")
	if dsn == "" {
		return errors.New("ZELIOR_DATABASE_URL is required")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{DisableAutomaticPing: true, Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return errors.New("initialize PostgreSQL driver")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	if migrate {
		provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.Files)
		if err != nil {
			return err
		}
		applied, err := provider.Up(ctx)
		if err != nil {
			return fmt.Errorf("apply migrations: %w", err)
		}
		log.Info("migrations complete", "applied", len(applied))
		return nil
	}

	key := os.Getenv("ZELIOR_JWT_SECRET")
	if len(key) < 32 {
		return errors.New("ZELIOR_JWT_SECRET must contain at least 32 bytes")
	}
	idle, err := duration("ZELIOR_SESSION_IDLE", 30*time.Minute)
	if err != nil {
		return err
	}
	lifetime, err := duration("ZELIOR_SESSION_LIFETIME", 8*time.Hour)
	if err != nil {
		return err
	}
	window, err := duration("ZELIOR_LOGIN_WINDOW", 15*time.Minute)
	if err != nil {
		return err
	}
	accountLimit, err := positiveInt("ZELIOR_LOGIN_ACCOUNT_LIMIT", 5)
	if err != nil {
		return err
	}
	ipLimit, err := positiveInt("ZELIOR_LOGIN_IP_LIMIT", 30)
	if err != nil {
		return err
	}
	origin := setting("ZELIOR_PUBLIC_ORIGIN", "http://localhost:8090")
	parsedOrigin, err := url.Parse(origin)
	if err != nil || (parsedOrigin.Scheme != "http" && parsedOrigin.Scheme != "https") ||
		parsedOrigin.Host == "" || parsedOrigin.User != nil || parsedOrigin.Path != "" ||
		parsedOrigin.RawQuery != "" || parsedOrigin.Fragment != "" || parsedOrigin.ForceQuery {
		return errors.New("ZELIOR_PUBLIC_ORIGIN must be an HTTP or HTTPS origin without a path")
	}
	client := redis.NewClient(&redis.Options{
		Addr: setting("ZELIOR_REDIS_ADDR", "127.0.0.1:6379"), Password: os.Getenv("ZELIOR_REDIS_PASSWORD"),
		ContextTimeoutEnabled: true,
	})
	defer client.Close()
	prefix := setting("ZELIOR_REDIS_PREFIX", rediskey.DefaultPrefix)
	service := &auth.Service{DB: db, Redis: client, Key: []byte(key), Prefix: prefix, Idle: idle, Lifetime: lifetime}
	router := httpapi.New(log, func(ctx context.Context) error {
		var currentSchema bool
		if err := sqlDB.QueryRowContext(ctx, `SELECT to_regclass('sys_operation_log') IS NOT NULL AND to_regclass('sys_login_log') IS NOT NULL
			AND to_regclass('sys_org') IS NULL AND to_regclass('auth_policy_revision') IS NULL`).Scan(&currentSchema); err != nil {
			return err
		}
		if !currentSchema {
			return errors.New("database migrations are pending")
		}
		return client.Ping(ctx).Err()
	})
	var proxies []string
	for proxy := range strings.SplitSeq(os.Getenv("ZELIOR_TRUSTED_PROXIES"), ",") {
		if proxy = strings.TrimSpace(proxy); proxy != "" {
			proxies = append(proxies, proxy)
		}
	}
	if err := router.SetTrustedProxies(proxies); err != nil {
		return err
	}
	httpapi.RegisterAuth(router, service, auth.LoginLimiter{
		Redis: client, Prefix: prefix, Window: window, AccountLimit: accountLimit, IPLimit: ipLimit,
	}, origin)
	httpapi.RegisterUsers(router, service, system.Users{DB: db}, origin)
	httpapi.RegisterRoles(router, service, system.Roles{DB: db}, origin)
	httpapi.RegisterMenus(router, service, system.Menus{DB: db}, origin)
	httpapi.RegisterOperationLogs(router, service, system.OperationLogs{DB: db})
	httpapi.RegisterLoginLogs(router, service, system.LoginLogs{DB: db})
	httpapi.RegisterMonitor(router, service, monitor.Monitor{
		Version: version, StartedAt: startedAt, DB: sqlDB,
		RedisPing: func(ctx context.Context) error { return client.Ping(ctx).Err() },
	})
	demoPage, err := web.Files.ReadFile("index.html")
	if err != nil {
		return err
	}
	router.GET("/", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", demoPage)
	})
	router.StaticFileFS("/assets/app.js", "app.js", http.FS(web.Files))
	router.StaticFileFS("/assets/style.css", "style.css", http.FS(web.Files))
	server := &http.Server{
		Addr: setting("ZELIOR_HTTP_ADDR", "127.0.0.1:8090"), Handler: router,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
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

func setting(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func duration(name string, fallback time.Duration) (time.Duration, error) {
	value, err := time.ParseDuration(setting(name, fallback.String()))
	if err != nil || value < time.Second || value%time.Second != 0 {
		return 0, fmt.Errorf("%s must be a positive duration in whole seconds", name)
	}
	return value, nil
}

func positiveInt(name string, fallback int) (int, error) {
	value, err := strconv.Atoi(setting(name, strconv.Itoa(fallback)))
	if err != nil || value < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return value, nil
}
