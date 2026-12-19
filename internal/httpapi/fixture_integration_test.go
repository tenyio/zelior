package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"zelior/internal/auth"
	"zelior/internal/core/cache"
	"zelior/internal/mail"
	"zelior/internal/monitor"
	"zelior/internal/openplatform"
	"zelior/internal/system"
	"zelior/internal/verification"
	"zelior/migrations"
)

type outbox struct{ last mail.Message }

func (o *outbox) Send(_ context.Context, m mail.Message) error { o.last = m; return nil }
func (o *outbox) code() string {
	_, s, _ := strings.Cut(o.last.Text, "验证码为 ")
	if len(s) < 6 {
		return ""
	}
	return s[:6]
}

type integrationFixture struct {
	mailbox               outbox
	operatorPassword      string
	db                    *gorm.DB
	client                *redis.Client
	prefix                string
	service               *auth.Service
	router                http.Handler
	parameters            system.Parameters
	dictionaries          system.Dictionaries
	jobs                  system.Jobs
	cacheJobs             *monitor.CacheJobs
	redisProbeUnavailable bool
}

func migrationFixture(t testing.TB) (*sql.DB, *goose.Provider) {
	t.Helper()
	dsn := os.Getenv("ZELIOR_TEST_DATABASE_URL")
	redisAddr := os.Getenv("ZELIOR_TEST_REDIS_ADDR")
	if dsn == "" || redisAddr == "" {
		t.Skip("set ZELIOR_TEST_DATABASE_URL and ZELIOR_TEST_REDIS_ADDR for an isolated, empty test database and Redis")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	// Each connection in the pool must see only this test's migration and seed data.
	schema := "zelior_test_" + strings.ToLower(rand.Text())
	cfg.RuntimeParams["search_path"] = schema
	sqlDB := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = sqlDB.Close() })
	name := pgx.Identifier{schema}.Sanitize()
	if _, err := sqlDB.ExecContext(t.Context(), "CREATE SCHEMA "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := sqlDB.ExecContext(ctx, "DROP SCHEMA "+name+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.CheckApplied(t.Context(), sqlDB, provider); !errors.Is(err, migrations.ErrPending) {
		t.Fatalf("empty database should have pending migrations: %v", err)
	}
	return sqlDB, provider
}

func newIntegrationFixture(t testing.TB) *integrationFixture {
	t.Helper()
	f := &integrationFixture{}
	redisAddr := os.Getenv("ZELIOR_TEST_REDIS_ADDR")
	sqlDB, provider := migrationFixture(t)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}))
	if err != nil {
		t.Fatal(err)
	}
	applied, err := provider.Up(t.Context())
	if want := len(provider.ListSources()); err != nil || want == 0 || len(applied) != want {
		t.Fatalf("fresh database applied %d of %d migrations: %v", len(applied), want, err)
	}
	applied, err = provider.Up(t.Context())
	if err != nil || len(applied) != 0 {
		t.Fatalf("repeated migration should be a no-op, applied=%d: %v", len(applied), err)
	}
	var oldPolicyTableExists bool
	if err := sqlDB.QueryRowContext(t.Context(), `SELECT to_regclass('auth_policy_revision') IS NOT NULL`).Scan(&oldPolicyTableExists); err != nil || oldPolicyTableExists {
		t.Fatalf("expected no retired policy table: exists=%t, err=%v", oldPolicyTableExists, err)
	}
	var oldCodeTableExists bool
	if err := sqlDB.QueryRowContext(t.Context(), `SELECT to_regclass('open_auth_code') IS NOT NULL`).Scan(&oldCodeTableExists); err != nil || oldCodeTableExists {
		t.Fatalf("expected no retired authorization-code table: exists=%t, err=%v", oldCodeTableExists, err)
	}
	var oldCacheQueueExists bool
	if err := sqlDB.QueryRowContext(t.Context(), `SELECT to_regclass('sys_business_cache_pending') IS NOT NULL`).Scan(&oldCacheQueueExists); err != nil || oldCacheQueueExists {
		t.Fatalf("expected no retired business cache queue: exists=%t, err=%v", oldCacheQueueExists, err)
	}
	client := redis.NewClient(&redis.Options{Addr: redisAddr, Password: os.Getenv("ZELIOR_TEST_REDIS_PASSWORD")})
	t.Cleanup(func() { _ = client.Close() })
	prefix := "zelior-test-" + strings.ToLower(rand.Text())
	service := &auth.Service{DB: db, Redis: client, Key: []byte(rand.Text()), Prefix: prefix, Idle: 30 * time.Minute, Lifetime: 8 * time.Hour}
	backend := cache.Backend{Redis: client, Prefix: prefix}
	parameterStore := system.NewParameters(t.Context(), db, backend)
	dictionaryStore := system.NewDictionaries(t.Context(), db, backend)
	cacheJobs := &monitor.CacheJobs{}
	jobsStore := system.Jobs{DB: db, LoginRetentionDays: 90, OperationRetentionDays: 180}

	router, err := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), RouterOptions{
		PublicOrigin: "http://localhost:8090",
		CheckReady: func(ctx context.Context) error {
			if err := migrations.CheckApplied(ctx, sqlDB, provider); err != nil {
				return err
			}
			return client.Ping(ctx).Err()
		},
	}, Services{
		Auth:          service,
		LoginLimiter:  auth.LoginLimiter{Redis: client, Prefix: prefix, Window: 15 * time.Minute, AccountLimit: 1, IPLimit: 30},
		Users:         system.Users{DB: db, Mail: &f.mailbox, Codes: verification.Service{Redis: client, Secret: service.Key, Prefix: prefix}},
		Roles:         system.Roles{DB: db},
		Menus:         system.Menus{DB: db},
		Parameters:    parameterStore,
		Dictionaries:  dictionaryStore,
		OperationLogs: system.OperationLogs{DB: db},
		LoginLogs:     system.LoginLogs{DB: db},
		OpenRegistry:  openplatform.Registry{DB: db, Development: true},
		Jobs:          jobsStore,
		Monitor: monitor.Monitor{
			Version: "test-build", StartedAt: time.Now().Add(-90 * time.Second), DB: sqlDB,
			CacheJobs:          cacheJobs,
			ReadCleanupResults: jobsStore.CleanupResults,
			RedisPing: func(ctx context.Context) error {
				if f.redisProbeUnavailable {
					return errors.New("simulated redis probe failure")
				}
				return client.Ping(ctx).Err()
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	f.db, f.client, f.prefix, f.service, f.router = db, client, prefix, service, router
	f.parameters, f.dictionaries, f.jobs, f.cacheJobs = parameterStore, dictionaryStore, jobsStore, cacheJobs
	return f
}

func (f *integrationFixture) requester(t testing.TB) func(string, string, any, string, int) *httptest.ResponseRecorder {
	return func(method, path string, body any, token string, expected int) *httptest.ResponseRecorder {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(payload))
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		recorder := httptest.NewRecorder()
		f.router.ServeHTTP(recorder, req)
		if recorder.Code != expected {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, recorder.Code, expected, recorder.Body)
		}
		return recorder
	}
}

func (f *integrationFixture) grantCreator(t *testing.T, codes ...string) {
	t.Helper()
	if err := f.db.Exec(`INSERT INTO sys_role_menu (role_id, menu_id)
			SELECT r.id, m.id FROM sys_role r CROSS JOIN sys_menu m
			WHERE r.code = 'creator' AND m.permission_code IN ?`, codes).Error; err != nil {
		t.Fatal(err)
	}
}

func (f *integrationFixture) readMenus(t *testing.T, token string) auth.MenuAccess {
	request := f.requester(t)
	t.Helper()
	response := request(http.MethodGet, "/api/v1/me/menus", nil, token, http.StatusOK)
	var result struct{ Data auth.MenuAccess }
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Data.Menus == nil || result.Data.Permissions == nil {
		t.Fatalf("invalid menu access response: %s", response.Body)
	}
	return result.Data
}

func (f *integrationFixture) loginOperator(t testing.TB) string {
	t.Helper()
	db, request := f.db, f.requester(t)
	operatorPassword := rand.Text()[:10]
	f.operatorPassword = operatorPassword
	if err := db.Exec(`INSERT INTO sys_user (username, display_name, password_hash)
		 VALUES ('operator', '操作员', ?)`, auth.HashPassword(operatorPassword)).Error; err != nil {
		t.Fatal(err)
	}
	fixtures := []string{
		`INSERT INTO sys_role (code, name) VALUES ('reader', '查询角色'), ('creator', '新增角色')`,
		`INSERT INTO sys_user_role (user_id, role_id)
		 SELECT u.id, r.id FROM sys_user u CROSS JOIN sys_role r
		 WHERE u.username = 'operator' AND r.code IN ('reader', 'creator')`,
		`INSERT INTO sys_role_menu (role_id, menu_id)
		 SELECT r.id, m.id FROM sys_role r CROSS JOIN sys_menu m
		 WHERE r.code = 'reader' AND m.permission_code = 'system:user:list'`,
	}
	for _, query := range fixtures {
		if err := db.Exec(query).Error; err != nil {
			t.Fatal(err)
		}
	}
	response := request(http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "operator", "password": operatorPassword}, "", http.StatusOK)
	var credentials struct{ Data auth.LoginResult }
	if err := json.Unmarshal(response.Body.Bytes(), &credentials); err != nil {
		t.Fatal(err)
	}
	return credentials.Data.Token
}
func newAdminFixture(t testing.TB) (*integrationFixture, string) {
	t.Helper()
	f := newIntegrationFixture(t)
	request := f.requester(t)
	input := auth.SetupInput{Username: "admin", DisplayName: "管理员", Password: rand.Text()[:10]}
	request(http.MethodPost, "/api/v1/setup", input, "", http.StatusCreated)
	response := request(http.MethodPost, "/api/v1/auth/login", map[string]string{"username": input.Username, "password": input.Password}, "", http.StatusOK)
	var result struct{ Data auth.LoginResult }
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Data.Token == "" {
		t.Fatalf("admin login failed: %v", err)
	}
	return f, result.Data.Token
}
