package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"zelior/internal/requestlog"
)

const loginAuditFailedKey = "login_audit_failed"

type healthStatus struct {
	Status string `json:"status" enums:"ok,unavailable"`
}

func newEngine(log *slog.Logger, checkReady func(context.Context) error) *gin.Engine {
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Header("Content-Security-Policy", "default-src 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'")
		c.Header("X-Content-Type-Options", "nosniff")
		var id [16]byte
		rand.Read(id[:])
		requestID := hex.EncodeToString(id[:])
		c.Header("X-Request-ID", requestID)
		ctx, timings := requestlog.WithTimings(c.Request.Context())
		c.Request = c.Request.WithContext(ctx)
		start := time.Now()
		c.Next()
		if c.GetBool(operationAuditFailedKey) {
			log.Warn("operation audit unavailable", "request_id", requestID, "method", c.Request.Method, "route", c.FullPath(), "status", c.Writer.Status())
		}
		if c.GetBool("login_message_failed") {
			log.Warn("login message unavailable", "request_id", requestID)
		}
		if c.GetBool(loginAuditFailedKey) {
			log.Warn("login audit unavailable", "request_id", requestID, "status", c.Writer.Status())
		}
		attrs := []slog.Attr{
			slog.String("request_id", requestID),
			slog.String("method", c.Request.Method),
			slog.String("route", c.FullPath()),
			slog.Int("status", c.Writer.Status()),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		}
		level := slog.LevelInfo
		if c.Writer.Status() >= http.StatusInternalServerError {
			level = slog.LevelError
		}
		if c.Request.Method == http.MethodGet && c.Writer.Status() == http.StatusServiceUnavailable && ctx.Err() == context.Canceled {
			// Keep the actual status and DB counters, but distinguish abandoned
			// reads during page navigation from dependency outages.
			attrs = append(attrs, slog.Bool("client_canceled", true))
		}
		log.LogAttrs(ctx, level, "http request", append(attrs, timings.Attributes()...)...)
	}, gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, _ any) {
		log.Error("http panic", "request_id", c.Writer.Header().Get("X-Request-ID"), "route", c.FullPath())
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"status": "error"})
	}))
	// @Summary 存活检查
	// @Tags 健康检查
	// @Produce json
	// @Success 200 {object} healthStatus "操作成功"
	// @Router /health/live [get]
	router.GET("/health/live", func(c *gin.Context) {
		c.JSON(http.StatusOK, healthStatus{Status: "ok"})
	})
	// @Summary 检查迁移与依赖就绪状态
	// @Tags 健康检查
	// @Produce json
	// @Success 200 {object} healthStatus "操作成功"
	// @Failure 503 {object} healthStatus "服务暂不可用"
	// @Router /health/ready [get]
	router.GET("/health/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
		defer cancel()
		if err := checkReady(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, healthStatus{Status: "unavailable"})
			return
		}
		c.JSON(http.StatusOK, healthStatus{Status: "ok"})
	})
	return router
}
