package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/system"
)

func RegisterAuth(router *gin.Engine, service *auth.Service, limiter auth.LoginLimiter, origin string) {
	api := router.Group("/api/v1")
	api.GET("/setup/status", func(c *gin.Context) {
		initialized, err := service.Initialized(c.Request.Context())
		if err != nil {
			unavailable(c)
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"initialized": initialized}})
	})
	api.POST("/setup", func(c *gin.Context) {
		var input auth.SetupInput
		if !bindJSON(c, origin, &input) {
			return
		}
		input.Username = strings.TrimSpace(input.Username)
		input.DisplayName = strings.TrimSpace(input.DisplayName)
		if input.Username == "" || input.DisplayName == "" {
			writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "初始化字段不能为空")
			return
		}
		err := service.Setup(c.Request.Context(), input)
		switch {
		case errors.Is(err, auth.ErrInitialized):
			writeError(c, http.StatusConflict, "ALREADY_INITIALIZED", "系统已初始化")
		case err != nil:
			unavailable(c)
		default:
			c.JSON(http.StatusCreated, gin.H{"data": gin.H{"initialized": true}})
		}
	})
	api.POST("/auth/login", func(c *gin.Context) {
		start := time.Now()
		c.Header("Cache-Control", "no-store")
		var input struct {
			Username string `json:"username" binding:"required,max=64"`
			Password string `json:"password" binding:"required,max=128"`
		}
		if !bindJSON(c, origin, &input) {
			return
		}
		ctx := c.Request.Context()
		username := strings.TrimSpace(input.Username)
		if username == "" || !validLogFilter(username, 64) {
			writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "账号不符合要求")
			return
		}
		ip := c.ClientIP()
		reason := "SERVICE_UNAVAILABLE"
		event := system.LoginLog{Username: username, IPAddress: normalizeLoginIP(ip), Result: "FAILURE", Reason: &reason}
		defer func() { recordLoginAudit(c, service, event, start) }()
		key, retry, err := limiter.Reserve(ctx, ip, username)
		if err != nil {
			unavailable(c)
			return
		}
		if retry > 0 {
			event.Result = "RATE_LIMITED"
			reason = "RATE_LIMITED"
			c.Header("Retry-After", strconv.Itoa(retry))
			writeError(c, http.StatusTooManyRequests, "RATE_LIMITED", "登录次数过多，请稍后重试")
			return
		}
		result, err := service.Login(ctx, username, input.Password)
		if result.UserID != 0 {
			event.UserID = &result.UserID
		}
		if errors.Is(err, auth.ErrCredentials) {
			reason = result.Reason
			writeError(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "账号或密码错误")
			return
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		if releaseErr := limiter.Release(cleanup, key); releaseErr != nil {
			_ = c.Error(releaseErr)
		}
		if err != nil {
			unavailable(c)
			return
		}
		event.Result, event.Reason = "SUCCESS", nil
		c.JSON(http.StatusOK, gin.H{"data": result})
	})
	api.GET("/me", protect(service, func(c *gin.Context, user auth.Account, _ string) {
		c.JSON(http.StatusOK, gin.H{"data": user})
	}))
	api.GET("/me/menus", protect(service, func(c *gin.Context, user auth.Account, _ string) {
		access, err := service.Menus(c.Request.Context(), user)
		switch {
		case errors.Is(err, auth.ErrSession):
			unauthorized(c)
		case err != nil:
			unavailable(c)
		default:
			c.JSON(http.StatusOK, gin.H{"data": access})
		}
	}))
	api.POST("/auth/logout", protect(service, func(c *gin.Context, _ auth.Account, sid string) {
		if err := service.Logout(c.Request.Context(), sid); err != nil {
			unavailable(c)
			return
		}
		c.Status(http.StatusNoContent)
	}))
	api.POST("/me/password", protect(service, func(c *gin.Context, user auth.Account, _ string) {
		var input struct {
			Current string `json:"current_password" binding:"required,max=128"`
			Next    string `json:"new_password" binding:"required,min=10,max=128"`
		}
		if !bindJSON(c, origin, &input) {
			return
		}
		err := service.ChangePassword(c.Request.Context(), user, input.Current, input.Next)
		switch {
		case errors.Is(err, auth.ErrCredentials):
			writeError(c, http.StatusBadRequest, "INVALID_CURRENT_PASSWORD", "当前密码错误")
		case errors.Is(err, auth.ErrSession):
			unauthorized(c)
		case err != nil:
			unavailable(c)
		default:
			c.Status(http.StatusNoContent)
		}
	}))
}

func protect(service *auth.Service, handler func(*gin.Context, auth.Account, string)) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			unauthorized(c)
			return
		}
		user, sid, err := service.Authenticate(c.Request.Context(), parts[1])
		if errors.Is(err, auth.ErrSession) {
			unauthorized(c)
			return
		}
		if err != nil {
			unavailable(c)
			return
		}
		handler(c, user, sid)
	}
}

func bindJSON(c *gin.Context, origin string, target any) bool {
	if incoming := c.GetHeader("Origin"); incoming != "" && !sameOrigin(incoming, origin) {
		writeError(c, http.StatusForbidden, "ORIGIN_DENIED", "请求来源不受信任")
		return false
	}
	if c.ContentType() != "application/json" {
		writeError(c, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "请求必须使用 JSON")
		return false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	if err := c.ShouldBindJSON(target); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "请求字段不符合要求")
		return false
	}
	return true
}

func sameOrigin(incoming, expected string) bool {
	parsed, err := url.Parse(incoming)
	return err == nil && parsed.Path == "" && strings.EqualFold(incoming, expected)
}

func parseDistinctIDs(values []string) ([]int64, bool) {
	ids := make([]int64, 0, len(values))
	seen := make(map[int64]bool, len(values))
	for _, value := range values {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id < 1 || seen[id] {
			return nil, false
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids, true
}

func unauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", "Bearer")
	writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "请重新登录")
}

func unavailable(c *gin.Context) {
	writeError(c, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "服务暂不可用")
}

func writeError(c *gin.Context, status int, code, message string) {
	c.Set(operationErrorCodeKey, code)
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message}, "request_id": c.Writer.Header().Get("X-Request-ID")})
}
