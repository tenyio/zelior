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
)

const loginAuditFailedKey = "login_audit_failed"

// New exposes the liveness and readiness probes for the API process.
func New(log *slog.Logger, checkReady func(context.Context) error) *gin.Engine {
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Header("Content-Security-Policy", "default-src 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'")
		c.Header("X-Content-Type-Options", "nosniff")
		var id [16]byte
		rand.Read(id[:])
		requestID := hex.EncodeToString(id[:])
		c.Header("X-Request-ID", requestID)
		start := time.Now()
		c.Next()
		if c.GetBool(operationAuditFailedKey) {
			log.Warn("operation audit unavailable", "request_id", requestID, "method", c.Request.Method, "route", c.FullPath(), "status", c.Writer.Status())
		}
		if c.GetBool(loginAuditFailedKey) {
			log.Warn("login audit unavailable", "request_id", requestID, "status", c.Writer.Status())
		}
		log.Info("http request", "request_id", requestID, "method", c.Request.Method,
			"route", c.FullPath(), "status", c.Writer.Status(), "duration_ms", time.Since(start).Milliseconds())
	}, gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, _ any) {
		log.Error("http panic", "request_id", c.Writer.Header().Get("X-Request-ID"), "route", c.FullPath())
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"status": "error"})
	}))
	router.GET("/health/live", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	router.GET("/health/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
		defer cancel()
		if err := checkReady(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	return router
}
