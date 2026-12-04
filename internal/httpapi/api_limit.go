package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/requestlog"
)

const apiLimiterContextKey = "api_rate_limiter"

func limitAPI(limiter auth.APILimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if path != "/api/v1" && !strings.HasPrefix(path, "/api/v1/") {
			return
		}
		if c.Request.Method == http.MethodPost && c.FullPath() == "/api/v1/auth/login" {
			return
		}
		ctx := c.Request.Context()
		start := time.Now()
		wait, err := limiter.CheckIP(ctx, c.ClientIP())
		requestlog.Record(ctx, requestlog.IngressLimit, start)
		if apiLimitDenied(c, wait, err) {
			c.Abort()
			return
		}
		c.Set(apiLimiterContextKey, limiter)
	}
}

func apiLimitDenied(c *gin.Context, wait int, err error) bool {
	if err != nil {
		unavailable(c)
		return true
	}
	if wait == 0 {
		return false
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Retry-After", strconv.Itoa(wait))
	writeError(c, http.StatusTooManyRequests, "RATE_LIMITED", fmt.Sprintf("请求过于频繁，请在 %d 秒后重试", wait))
	return true
}
