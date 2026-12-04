package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"zelior/internal/auth"
	"zelior/internal/rediskey"
)

func verifyAPILimits(t *testing.T, service *auth.Service, client *redis.Client, prefix, adminToken, operatorToken string) {
	t.Helper()
	newReplica := func(cache redis.Scripter) *gin.Engine {
		router, err := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), RouterOptions{}, Services{
			Auth: service,
			APILimiter: auth.APILimiter{
				Redis: cache, Prefix: prefix, Window: time.Minute, IPLimit: 3, UserRouteLimit: 1,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		probe := protect(service, func(c *gin.Context, _ auth.Account, _ string) { c.Status(http.StatusNoContent) })
		router.GET("/api/v1/quota/items/:id", probe)
		router.POST("/api/v1/quota/items/:id", probe)
		return router
	}
	first, second := newReplica(client), newReplica(client)
	check := func(router *gin.Engine, method, path, remote, token string, want int) {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		req.RemoteAddr = remote
		req.Header.Set("X-Forwarded-For", "192.0.2.44")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s returned %d, expected %d: %s", method, path, res.Code, want, res.Body)
		}
		if want == http.StatusTooManyRequests {
			seconds, err := strconv.Atoi(res.Header().Get("Retry-After"))
			if err != nil || seconds < 1 || seconds > 60 || !strings.Contains(res.Body.String(), "RATE_LIMITED") {
				t.Fatalf("unexpected limit response: retry=%q, %s", res.Header().Get("Retry-After"), res.Body)
			}
		}
	}

	// A second IP and resource ID still share the first user's GET route quota.
	check(first, http.MethodGet, "/api/v1/quota/items/1", "192.0.2.1:1234", adminToken, http.StatusNoContent)
	check(second, http.MethodGet, "/api/v1/quota/items/2", "192.0.2.2:1234", adminToken, http.StatusTooManyRequests)
	check(second, http.MethodGet, "/api/v1/quota/items/2", "192.0.2.2:1234", operatorToken, http.StatusNoContent)
	check(second, http.MethodPost, "/api/v1/quota/items/2", "192.0.2.2:1234", adminToken, http.StatusNoContent)
	check(first, http.MethodGet, "/api/v1/me", "192.0.2.1:1234", adminToken, http.StatusOK)

	// The IP budget applies before auth, rejects across instances, and ignores
	// forwarded headers from untrusted connections.
	const remote = "192.0.2.3:1234"
	check(first, http.MethodGet, "/api/v1/me", remote, "", http.StatusUnauthorized)
	check(second, http.MethodGet, "/api/v1/setup/status", remote, "", http.StatusOK)
	check(first, http.MethodGet, "/api/v1/unknown", remote, "", http.StatusNotFound)
	check(second, http.MethodGet, "/api/v1/me", remote, operatorToken, http.StatusTooManyRequests)
	check(first, http.MethodGet, "/health/live", remote, "", http.StatusOK)
	check(second, http.MethodPost, "/api/v1/auth/login", remote, "", http.StatusUnsupportedMediaType)

	key := rediskey.APILimitIP(prefix, "192.0.2.3")
	if ttl, err := client.PTTL(t.Context(), key).Result(); err != nil || ttl <= 0 || ttl > time.Minute {
		t.Fatalf("expected an active Redis quota with a finite TTL: %v, %v", ttl, err)
	}
	closed := redis.NewClient(client.Options())
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	offline := newReplica(closed)
	check(offline, http.MethodGet, "/api/v1/me", remote, operatorToken, http.StatusServiceUnavailable)
	check(offline, http.MethodGet, "/health/live", remote, "", http.StatusOK)
}
