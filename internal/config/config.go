package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
	"zelior/internal/rediskey"
)

type Config struct {
	Active string `toml:"active"`
	HTTP   struct {
		Address        string   `toml:"address"`
		PublicOrigin   string   `toml:"public_origin"`
		TrustedProxies []string `toml:"trusted_proxies"`
		FrontendDir    string   `toml:"frontend_dir"`
	} `toml:"http"`
	Database struct {
		URL string `toml:"url"`
	} `toml:"database"`
	Redis struct {
		Address  string `toml:"address"`
		Password string `toml:"password"`
		Prefix   string `toml:"prefix"`
		DB       int    `toml:"db"`
	} `toml:"redis"`
	Attachments struct {
		Dir string `toml:"dir"`
		// Accept earlier TOML files with strict decoding. These fields are ignored.
		LegacyEndpoint  string `toml:"minio_endpoint"`
		LegacyBucket    string `toml:"minio_bucket"`
		LegacyAccessKey string `toml:"minio_access_key"`
		LegacySecretKey string `toml:"minio_secret_key"`
		StorageKey      string `toml:"storage_key"`
		LegacyEndpoints string `toml:"minio_allowed_endpoints"`
	} `toml:"attachments"`
	Cache struct {
		Backend string `toml:"backend"`
	} `toml:"cache"`
	Log struct {
		RetentionDays int `toml:"retention_days"`
	} `toml:"log"`
	Audit struct {
		LoginRetentionDays     int `toml:"login_retention_days"`
		OperationRetentionDays int `toml:"operation_retention_days"`
	} `toml:"audit"`
	RateLimit struct {
		Window         string `toml:"window"`
		IPLimit        int    `toml:"ip_limit"`
		UserRouteLimit int    `toml:"user_route_limit"`
	} `toml:"rate_limit"`
	Auth struct {
		JWTSecret         string `toml:"jwt_secret"`
		SessionIdle       string `toml:"session_idle"`
		SessionLifetime   string `toml:"session_lifetime"`
		LoginWindow       string `toml:"login_window"`
		LoginAccountLimit int    `toml:"login_account_limit"`
		LoginIPLimit      int    `toml:"login_ip_limit"`
	} `toml:"auth"`
	OpenPlatform struct {
		Issuer                string `toml:"issuer"`
		SigningKeyFile        string `toml:"signing_key_file"`
		PreviousPublicKeyFile string `toml:"previous_public_key_file"`
	} `toml:"open_platform"`

	SessionIdle     time.Duration `toml:"-"`
	SessionLifetime time.Duration `toml:"-"`
	LoginWindow     time.Duration `toml:"-"`
	APIWindow       time.Duration `toml:"-"`
}

// Load reads TOML from configs/ under the working directory, or one explicit
// file selected through ZELIOR_CONFIG.
func Load(migrate bool) (Config, error) {
	return load(".", os.LookupEnv, migrate)
}

type lookupEnv func(string) (string, bool)

func load(dir string, env lookupEnv, migrate bool) (Config, error) {
	var c Config
	c.Active = "prod"
	c.HTTP.Address = "127.0.0.1:8090"
	c.HTTP.PublicOrigin = "http://localhost:8090"
	c.Redis.Address = "127.0.0.1:6379"
	c.Redis.Prefix = rediskey.DefaultPrefix
	c.Cache.Backend = "memory"
	c.Log.RetentionDays = 7
	c.Audit.LoginRetentionDays = 90
	c.Audit.OperationRetentionDays = 180
	c.RateLimit.Window = "1m"
	c.RateLimit.IPLimit = 600
	c.RateLimit.UserRouteLimit = 120
	c.Auth.SessionIdle = "30m"
	c.Auth.SessionLifetime = "8h"
	c.Auth.LoginWindow = "15m"
	c.Auth.LoginAccountLimit = 5
	c.Auth.LoginIPLimit = 30

	if path, _ := env("ZELIOR_CONFIG"); path != "" {
		if err := readFile(path, false, &c); err != nil {
			return Config{}, err
		}
	} else {
		for _, name := range []string{"config.toml", "config.local.toml"} {
			if err := readFile(filepath.Join(dir, "configs", name), true, &c); err != nil {
				return Config{}, err
			}
		}
	}

	override(env, "ZELIOR_DATABASE_URL", &c.Database.URL)
	if strings.TrimSpace(c.Database.URL) == "" {
		return Config{}, errors.New("database.url (ZELIOR_DATABASE_URL) is required")
	}
	if raw, _ := env("ZELIOR_LOG_RETENTION_DAYS"); raw != "" {
		days, err := strconv.Atoi(raw)
		if err != nil {
			return Config{}, errors.New("log.retention_days (ZELIOR_LOG_RETENTION_DAYS) must be an integer")
		}
		c.Log.RetentionDays = days
	}
	if c.Log.RetentionDays < 0 || c.Log.RetentionDays > 36500 {
		return Config{}, errors.New("log.retention_days (ZELIOR_LOG_RETENTION_DAYS) must be between 0 and 36500 days")
	}
	if migrate {
		return c, nil
	}
	if err := c.loadServer(env); err != nil {
		return Config{}, err
	}
	return c, nil
}

func readFile(path string, optional bool, dest *Config) error {
	file, err := os.Open(path)
	if optional && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open TOML configuration: %w", err)
	}
	defer file.Close()
	if err := toml.NewDecoder(file).DisallowUnknownFields().Decode(dest); err != nil {
		// Decoder diagnostics can contain source text, including credentials.
		var unknown *toml.StrictMissingError
		var invalid *toml.DecodeError
		switch {
		case errors.As(err, &unknown) && len(unknown.Errors) > 0:
			line, column := unknown.Errors[0].Position()
			return fmt.Errorf("unknown TOML setting in %q at line %d, column %d", path, line, column)
		case errors.As(err, &invalid):
			line, column := invalid.Position()
			return fmt.Errorf("invalid TOML configuration in %q at line %d, column %d", path, line, column)
		default:
			return fmt.Errorf("cannot decode TOML configuration in %q", path)
		}
	}
	return nil
}

func (c *Config) loadServer(env lookupEnv) error {
	if active, _ := env("ZELIOR_ACTIVE"); active != "" {
		c.Active = active
	}
	if c.Active != "prod" && !c.IsDevelopment() {
		return errors.New("active (ZELIOR_ACTIVE) must be dev, local or prod")
	}
	override(env, "ZELIOR_STORAGE_KEY", &c.Attachments.StorageKey)
	override(env, "ZELIOR_ATTACHMENT_DIR", &c.Attachments.Dir)
	override(env, "ZELIOR_REDIS_PASSWORD", &c.Redis.Password)
	override(env, "ZELIOR_JWT_SECRET", &c.Auth.JWTSecret)
	override(env, "ZELIOR_OPEN_ISSUER", &c.OpenPlatform.Issuer)
	override(env, "ZELIOR_OPEN_SIGNING_KEY_FILE", &c.OpenPlatform.SigningKeyFile)
	override(env, "ZELIOR_OPEN_PREVIOUS_PUBLIC_KEY_FILE", &c.OpenPlatform.PreviousPublicKeyFile)
	if (c.OpenPlatform.Issuer == "") != (c.OpenPlatform.SigningKeyFile == "") ||
		(c.OpenPlatform.Issuer == "" && c.OpenPlatform.PreviousPublicKeyFile != "") {
		return errors.New("open_platform.issuer and signing_key_file must be configured together")
	}
	for _, setting := range []struct {
		env    string
		target *string
	}{
		{"ZELIOR_HTTP_ADDR", &c.HTTP.Address},
		{"ZELIOR_PUBLIC_ORIGIN", &c.HTTP.PublicOrigin},
		{"ZELIOR_FRONTEND_DIR", &c.HTTP.FrontendDir},
		{"ZELIOR_REDIS_ADDR", &c.Redis.Address},
		{"ZELIOR_REDIS_PREFIX", &c.Redis.Prefix},
		{"ZELIOR_CACHE_BACKEND", &c.Cache.Backend},
		{"ZELIOR_SESSION_IDLE", &c.Auth.SessionIdle},
		{"ZELIOR_SESSION_LIFETIME", &c.Auth.SessionLifetime},
		{"ZELIOR_LOGIN_WINDOW", &c.Auth.LoginWindow},
		{"ZELIOR_API_RATE_WINDOW", &c.RateLimit.Window},
	} {
		if value, _ := env(setting.env); value != "" {
			*setting.target = value
		}
	}
	if c.Cache.Backend != "memory" && c.Cache.Backend != "redis" {
		return errors.New("cache.backend (ZELIOR_CACHE_BACKEND) must be memory or redis")
	}
	if proxies, ok := env("ZELIOR_TRUSTED_PROXIES"); ok {
		c.HTTP.TrustedProxies = nil
		for part := range strings.SplitSeq(proxies, ",") {
			if proxy := strings.TrimSpace(part); proxy != "" {
				c.HTTP.TrustedProxies = append(c.HTTP.TrustedProxies, proxy)
			}
		}
	}
	if len(c.Auth.JWTSecret) < 32 {
		return errors.New("auth.jwt_secret (ZELIOR_JWT_SECRET) must contain at least 32 bytes")
	}
	if strings.TrimSpace(c.HTTP.Address) == "" || strings.TrimSpace(c.Redis.Address) == "" || strings.TrimSpace(c.Redis.Prefix) == "" {
		return errors.New("http.address, redis.address and redis.prefix must be nonempty")
	}
	origin, err := url.Parse(c.HTTP.PublicOrigin)
	if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") ||
		origin.Host == "" || origin.User != nil || origin.Path != "" ||
		origin.RawQuery != "" || origin.Fragment != "" || origin.ForceQuery {
		return errors.New("http.public_origin (ZELIOR_PUBLIC_ORIGIN) must be an HTTP or HTTPS origin without a path")
	}
	for _, setting := range []struct {
		name   string
		value  string
		target *time.Duration
	}{
		{"auth.session_idle", c.Auth.SessionIdle, &c.SessionIdle},
		{"auth.session_lifetime", c.Auth.SessionLifetime, &c.SessionLifetime},
		{"auth.login_window", c.Auth.LoginWindow, &c.LoginWindow},
		{"rate_limit.window", c.RateLimit.Window, &c.APIWindow},
	} {
		value, err := time.ParseDuration(setting.value)
		if err != nil || value < time.Second || value%time.Second != 0 {
			return fmt.Errorf("%s must be a positive duration in whole seconds", setting.name)
		}
		*setting.target = value
	}
	for _, setting := range []struct {
		name   string
		env    string
		target *int
		min    int
		max    int
	}{
		{"auth.login_account_limit", "ZELIOR_LOGIN_ACCOUNT_LIMIT", &c.Auth.LoginAccountLimit, 1, 0},
		{"auth.login_ip_limit", "ZELIOR_LOGIN_IP_LIMIT", &c.Auth.LoginIPLimit, 1, 0},
		{"rate_limit.ip_limit", "ZELIOR_API_RATE_IP_LIMIT", &c.RateLimit.IPLimit, 1, 0},
		{"rate_limit.user_route_limit", "ZELIOR_API_RATE_USER_ROUTE_LIMIT", &c.RateLimit.UserRouteLimit, 1, 0},
		{"audit.login_retention_days", "ZELIOR_AUDIT_LOGIN_RETENTION_DAYS", &c.Audit.LoginRetentionDays, 0, 36500},
		{"audit.operation_retention_days", "ZELIOR_AUDIT_OPERATION_RETENTION_DAYS", &c.Audit.OperationRetentionDays, 0, 36500},
		{"redis.db", "ZELIOR_REDIS_DB", &c.Redis.DB, 0, 0},
	} {
		if raw, _ := env(setting.env); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil {
				return fmt.Errorf("%s (%s) must be an integer greater than or equal to %d", setting.name, setting.env, setting.min)
			}
			*setting.target = value
		}
		if *setting.target < setting.min || (setting.max > 0 && *setting.target > setting.max) {
			if setting.max > 0 {
				return fmt.Errorf("%s (%s) must be between %d and %d days", setting.name, setting.env, setting.min, setting.max)
			}
			if setting.min == 0 {
				return fmt.Errorf("%s (%s) must be a nonnegative integer", setting.name, setting.env)
			}
			return fmt.Errorf("%s (%s) must be a positive integer", setting.name, setting.env)
		}
	}
	return nil
}

func (c Config) IsDevelopment() bool {
	return c.Active == "dev" || c.Active == "local"
}

func override(env lookupEnv, name string, target *string) {
	if value, ok := env(name); ok {
		*target = value
	}
}
