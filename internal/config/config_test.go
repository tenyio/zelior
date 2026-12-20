package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLoadConfigurationPrecedence(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, filepath.Join("configs", "config.toml"), `
active = "dev"
[http]
address = "127.0.0.1:9000"
trusted_proxies = ["127.0.0.1"]
[redis]
prefix = "file-prefix"
[auth]
session_idle = "45m"
login_account_limit = 8
[audit]
login_retention_days = 60
[log]
retention_days = 45
[rate_limit]
window = "2m"
ip_limit = 800
`)
	writeConfig(t, dir, filepath.Join("configs", "config.local.toml"), `
active = "local"
[attachments]
dir = "assets"
minio_bucket = "old"
minio_allowed_endpoints = "ignored"
[database]
url = "postgres://local"
[redis]
password = "local-fixture"
[auth]
jwt_secret = "abcdefghijklmnopqrstuvwxyz012345"
login_account_limit = 9
`)
	c, err := load(dir, fromEnv(map[string]string{
		"ZELIOR_HTTP_ADDR":                      "127.0.0.1:9100",
		"ZELIOR_TRUSTED_PROXIES":                " 192.0.2.0/24, , 198.51.100.7 ",
		"ZELIOR_REDIS_PASSWORD":                 "",
		"ZELIOR_LOGIN_IP_LIMIT":                 "42",
		"ZELIOR_ACTIVE":                         "prod",
		"ZELIOR_AUDIT_OPERATION_RETENTION_DAYS": "0",
		"ZELIOR_LOG_RETENTION_DAYS":             "15",
		"ZELIOR_API_RATE_USER_ROUTE_LIMIT":      "240",
	}), false)
	if c.Attachments.Dir != "assets" {
		t.Fatal("storage override not applied")
	}
	if err != nil {
		t.Fatal(err)
	}
	if c.HTTP.Address != "127.0.0.1:9100" || !reflect.DeepEqual(c.HTTP.TrustedProxies, []string{"192.0.2.0/24", "198.51.100.7"}) ||
		c.Active != "prod" || c.IsDevelopment() ||
		c.Database.URL != "postgres://local" || c.Redis.Password != "" ||
		c.Audit.LoginRetentionDays != 60 || c.Audit.OperationRetentionDays != 0 ||
		c.Log.RetentionDays != 15 ||
		c.APIWindow != 2*time.Minute || c.RateLimit.IPLimit != 800 || c.RateLimit.UserRouteLimit != 240 ||
		c.SessionIdle != 45*time.Minute || c.SessionLifetime != 8*time.Hour || c.Auth.LoginAccountLimit != 9 || c.Auth.LoginIPLimit != 42 {
		t.Fatal("configuration precedence did not match defaults, TOML, local overrides and environment")
	}

	path := writeConfig(t, dir, "deployment.toml", `
[database]
url = "postgres://deployment"
[auth]
session_idle = "invalid"
`)
	env := fromEnv(map[string]string{"ZELIOR_CONFIG": path})
	c, err = load(dir, env, true)
	if err != nil || c.Database.URL != "postgres://deployment" || c.Redis.Prefix != "zelior" || c.Log.RetentionDays != 7 {
		t.Fatalf("migration should use only explicit TOML and database settings: %v", err)
	}
	if _, err := load(dir, env, false); err == nil || !strings.Contains(err.Error(), "auth.jwt_secret") {
		t.Fatalf("explicit configuration should not use the local JWT secret: %v", err)
	}
}

func TestLoadActiveEnvironment(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, filepath.Join("configs", "config.toml"), `
[database]
url = "postgres://fixture"
[auth]
jwt_secret = "abcdefghijklmnopqrstuvwxyz012345"
`)
	for _, tt := range []struct {
		override    string
		active      string
		development bool
	}{
		{active: "prod"},
		{override: "dev", active: "dev", development: true},
		{override: "local", active: "local", development: true},
		{override: "prod", active: "prod"},
	} {
		cfg, err := load(dir, fromEnv(map[string]string{"ZELIOR_ACTIVE": tt.override}), false)
		if err != nil || cfg.Active != tt.active || cfg.IsDevelopment() != tt.development {
			t.Errorf("ZELIOR_ACTIVE %q selected %q, development=%v: %v", tt.override, cfg.Active, cfg.IsDevelopment(), err)
		}
	}
	if _, err := load(dir, fromEnv(map[string]string{"ZELIOR_ACTIVE": "invalid"}), false); err == nil {
		t.Fatal("expected an invalid active environment to be rejected")
	}
}

func TestLoadCacheBackend(t *testing.T) {
	dir := t.TempDir()
	base := `[database]
url = "postgres://fixture"
[auth]
jwt_secret = "abcdefghijklmnopqrstuvwxyz012345"
`
	for _, tt := range []struct{ name, setting, env, want string }{
		{name: "default", want: "memory"},
		{name: "TOML", setting: "\n[cache]\nbackend = \"redis\"\n", want: "redis"},
		{name: "override", setting: "\n[cache]\nbackend = \"redis\"\n", env: "memory", want: "memory"},
		{name: "invalid", env: "unknown"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := writeConfig(t, dir, "cache.toml", base+tt.setting)
			cfg, err := load(dir, fromEnv(map[string]string{"ZELIOR_CONFIG": path, "ZELIOR_CACHE_BACKEND": tt.env}), false)
			if tt.want == "" {
				if err == nil || !strings.Contains(err.Error(), "cache.backend (ZELIOR_CACHE_BACKEND)") {
					t.Fatalf("expected a cache backend configuration error, got %v", err)
				}
				return
			}
			if err != nil || cfg.Cache.Backend != tt.want {
				t.Fatalf("cache backend = %q, want %q: %v", cfg.Cache.Backend, tt.want, err)
			}
		})
	}
}

func TestLoadRedisDB(t *testing.T) {
	dir := t.TempDir()
	base := `
[database]
url = "postgres://fixture"
[auth]
jwt_secret = "abcdefghijklmnopqrstuvwxyz012345"
`
	for _, tt := range []struct {
		name    string
		setting string
		env     string
		want    int
		invalid bool
	}{
		{name: "default"},
		{name: "TOML", setting: "db = 3", want: 3},
		{name: "env", setting: "db = 3", env: "5", want: 5},
		{name: "explicit zero", setting: "db = 3", env: "0"},
		{name: "negative TOML", setting: "db = -1", invalid: true},
		{name: "negative env", env: "-1", invalid: true},
		{name: "nonnumeric env", env: "other", invalid: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := writeConfig(t, dir, "redis.toml", base+"\n[redis]\n"+tt.setting+"\n")
			cfg, err := load(dir, fromEnv(map[string]string{"ZELIOR_CONFIG": path, "ZELIOR_REDIS_DB": tt.env}), false)
			if tt.invalid {
				if err == nil || !strings.Contains(err.Error(), "redis.db (ZELIOR_REDIS_DB)") {
					t.Fatalf("expected a Redis DB configuration error, got %v", err)
				}
				return
			}
			if err != nil || cfg.Redis.DB != tt.want {
				t.Fatalf("got Redis DB %d, want %d: %v", cfg.Redis.DB, tt.want, err)
			}
		})
	}
}

func TestLoadConfigurationErrorsDoNotIncludeValues(t *testing.T) {
	dir := t.TempDir()
	for _, tt := range []struct{ text, want string }{
		{"[auth]\njwt_secert = \"credential-fixture\"", "unknown TOML setting"},
		{"[auth]\nlogin_ip_limit = \"credential-fixture\"", "invalid TOML configuration"},
		{"[auth]\njwt_secret = \"credential-fixture", "invalid TOML configuration"},
	} {
		path := writeConfig(t, dir, "invalid.toml", tt.text)
		_, err := load(dir, fromEnv(map[string]string{"ZELIOR_CONFIG": path}), false)
		if err == nil || !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), "credential-fixture") {
			t.Fatalf("expected safe diagnostic %q", tt.want)
		}
	}
}

func fromEnv(env map[string]string) lookupEnv {
	return func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}
}

func writeConfig(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
