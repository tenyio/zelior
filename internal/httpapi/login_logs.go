package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/system"
)

func RegisterLoginLogs(router *gin.Engine, service *auth.Service, logs system.LoginLogs) {
	routes := router.Group("/api/v1/login-logs")
	// @Summary 查询登录日志
	// @Tags 登录日志
	// @Description 所需权限：system:login-log:list
	// @Security BearerAuth
	// @Produce json
	// @Param page query integer false "页码" default(1) minimum(1) maximum(1000000)
	// @Param page_size query integer false "每页记录数" default(20) minimum(1) maximum(100)
	// @Param username query string false "提交的账号"
	// @Param ip_address query string false "完整 IP 地址"
	// @Param result query string false "处理结果" Enums(SUCCESS,FAILURE,RATE_LIMITED)
	// @Param from query string false "起始时间，RFC 3339"
	// @Param to query string false "结束时间，RFC 3339"
	// @Param request_id query string false "请求 ID"
	// @Success 200 {object} swaggerPage{data=[]system.LoginLog} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/login-logs [get]
	routes.GET("", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		page, pageErr := strconv.Atoi(c.DefaultQuery("page", "1"))
		size, sizeErr := strconv.Atoi(c.DefaultQuery("page_size", "20"))
		from, fromOK := parseLogTime(c.Query("from"))
		to, toOK := parseLogTime(c.Query("to"))
		ip := strings.TrimSpace(c.Query("ip_address"))
		address := normalizeLoginIP(ip)
		filters := system.LoginLogQuery{
			Page: page, Size: size, From: from, To: to,
			Username: strings.TrimSpace(c.Query("username")),
			Result:   c.Query("result"), RequestID: strings.TrimSpace(c.Query("request_id")),
		}
		if address != nil {
			filters.IPAddress = *address
		}
		if pageErr != nil || sizeErr != nil || page < 1 || page > 1_000_000 || size < 1 || size > 100 ||
			!fromOK || !toOK || (!from.IsZero() && !to.IsZero() && !from.Before(to)) ||
			(ip != "" && address == nil) || !validLogFilter(filters.Username, 64) || !validLogFilter(filters.RequestID, 128) ||
			(filters.Result != "" && filters.Result != "SUCCESS" && filters.Result != "FAILURE" && filters.Result != "RATE_LIMITED") {
			invalidLoginLogQuery(c)
			return
		}
		rows, total, err := logs.List(c.Request.Context(), account, filters)
		if !loginLogError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": rows, "total": total, "page": page, "page_size": size})
		}
	}))
	// @Summary 获取登录日志详情
	// @Tags 登录日志
	// @Description 所需权限：system:login-log:read
	// @Security BearerAuth
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Success 200 {object} swaggerData{data=system.LoginLog} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/login-logs/{id} [get]
	routes.GET("/:id", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidLoginLogQuery(c)
			return
		}
		row, err := logs.Get(c.Request.Context(), account, id)
		if !loginLogError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
}

func normalizeLoginIP(value string) *string {
	ip, err := netip.ParseAddr(value)
	if err != nil || ip.Zone() != "" {
		return nil
	}
	text := ip.Unmap().String()
	return &text
}

const deviceCookie = "Zelior-Device"

func rememberBrowser(c *gin.Context, sid, origin string) {
	value, err := c.Cookie(deviceCookie)
	if err != nil || len(value) != 26 {
		value = rand.Text()
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(deviceCookie, value, 100*24*60*60, "/", "", strings.HasPrefix(origin, "https://") || c.Request.TLS != nil, true)
	c.Set("device_hash", fmt.Sprintf("%x", sha256.Sum256([]byte(value))))
	c.Set("device_session", sid)
}
func recordLoginAudit(c *gin.Context, users system.Users, event system.LoginLog, start time.Time) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), time.Second)
	defer cancel()
	event.RequestID = c.Writer.Header().Get("X-Request-ID")
	event.DurationMS = time.Since(start).Milliseconds()
	logs := system.LoginLogs{DB: users.DB}
	id, err := logs.Record(ctx, event)
	if err != nil {
		c.Set(loginAuditFailedKey, true)
		return
	}
	// Delivery must never roll back the login audit or invalidate a successful session.
	if event.Result == "SUCCESS" && event.UserID != nil {
		if err := users.NotifyLogin(ctx, *event.UserID, id, c.Request.UserAgent(), c.GetString("device_hash"), c.GetString("device_session")); err != nil {
			c.Set("login_message_failed", true)
		}
	}
}

func invalidLoginLogQuery(c *gin.Context) {
	writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "登录日志查询参数不符合要求")
}

func loginLogError(c *gin.Context, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, auth.ErrSession):
		unauthorized(c)
	case errors.Is(err, auth.ErrForbidden):
		writeError(c, http.StatusForbidden, "FORBIDDEN", "没有查看登录日志的权限")
	case errors.Is(err, system.ErrLoginLogNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "登录日志不存在")
	default:
		unavailable(c)
	}
	return true
}
