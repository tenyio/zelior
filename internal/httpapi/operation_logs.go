package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/system"
)

const operationErrorCodeKey = "operation_error_code"
const operationAuditFailedKey = "operation_audit_failed"

func RegisterOperationLogs(router *gin.Engine, service *auth.Service, logs system.OperationLogs) {
	routes := router.Group("/api/v1/operation-logs")
	// @Summary 查询操作日志
	// @Tags 操作日志
	// @Description 所需权限：system:operation-log:list
	// @Security BearerAuth
	// @Produce json
	// @Param page query integer false "页码" default(1) minimum(1) maximum(1000000)
	// @Param page_size query integer false "每页记录数" default(20) minimum(1) maximum(100)
	// @Param actor query string false "操作者"
	// @Param operation_code query string false "操作标识"
	// @Param result query string false "处理结果" Enums(SUCCESS,FAILURE)
	// @Param from query string false "起始时间，RFC 3339"
	// @Param to query string false "结束时间，RFC 3339"
	// @Param request_id query string false "请求 ID"
	// @Success 200 {object} swaggerPage{data=[]system.OperationLog} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/operation-logs [get]
	routes.GET("", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		page, pageErr := strconv.Atoi(c.DefaultQuery("page", "1"))
		size, sizeErr := strconv.Atoi(c.DefaultQuery("page_size", "20"))
		from, fromOK := parseLogTime(c.Query("from"))
		to, toOK := parseLogTime(c.Query("to"))
		filters := system.OperationLogQuery{
			Page: page, Size: size, From: from, To: to,
			Actor: strings.TrimSpace(c.Query("actor")), OperationCode: strings.TrimSpace(c.Query("operation_code")),
			Result: c.Query("result"), RequestID: strings.TrimSpace(c.Query("request_id")),
		}
		if pageErr != nil || sizeErr != nil || page < 1 || page > 1_000_000 || size < 1 || size > 100 ||
			!fromOK || !toOK || (!from.IsZero() && !to.IsZero() && !from.Before(to)) ||
			!validLogFilter(filters.Actor, 64) || !validLogFilter(filters.OperationCode, 128) ||
			!validLogFilter(filters.RequestID, 128) ||
			(filters.Result != "" && filters.Result != "SUCCESS" && filters.Result != "FAILURE") {
			invalidLogQuery(c)
			return
		}
		rows, total, err := logs.List(c.Request.Context(), account, filters)
		if !operationLogError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": rows, "total": total, "page": page, "page_size": size})
		}
	}))
	// @Summary 获取操作日志详情
	// @Tags 操作日志
	// @Description 所需权限：system:operation-log:read
	// @Security BearerAuth
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Success 200 {object} swaggerData{data=system.OperationLog} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/operation-logs/{id} [get]
	routes.GET("/:id", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidLogQuery(c)
			return
		}
		row, err := logs.Get(c.Request.Context(), account, id)
		if !operationLogError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
}

func parseLogTime(value string) (time.Time, bool) {
	if value == "" {
		return time.Time{}, true
	}
	at, err := time.Parse(time.RFC3339, value)
	return at, err == nil && !at.IsZero()
}

func validLogFilter(value string, limit int) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= limit && !strings.ContainsRune(value, 0)
}

func invalidLogQuery(c *gin.Context) {
	writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "操作日志查询参数不符合要求")
}

func operationLogError(c *gin.Context, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, auth.ErrSession):
		unauthorized(c)
	case errors.Is(err, auth.ErrForbidden):
		writeError(c, http.StatusForbidden, "FORBIDDEN", "没有查看操作日志的权限")
	case errors.Is(err, system.ErrOperationLogNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "操作日志不存在")
	default:
		unavailable(c)
	}
	return true
}

func protectWrite(service *auth.Service, operation, targetType string, handler func(*gin.Context, auth.Account, string)) gin.HandlerFunc {
	return protect(service, func(c *gin.Context, actor auth.Account, sid string) {
		start := time.Now()
		handler(c, actor, sid)
		if c.Writer.Status() < http.StatusBadRequest {
			invalidateWorkspace(c, operation, true)
			switch operation {
			case system.RoleGrant, system.RoleUpdate, system.RoleDelete, system.UserGrant,
				system.UserUpdate, system.UserDelete, system.UserResetPassword:
				service.NotifyAccessChanges(c.Request.Context())
			}
			return
		}
		var targetID *int64
		target := c.Param("id")
		switch {
		case operation == system.ProfileUpdate || operation == system.WorkspaceUpdate || operation == system.PasswordUpdate || operation == system.PreferenceUpdate:
			target = strconv.FormatInt(actor.ID, 10)
		case targetType == "DICT_ITEM":
			target = c.Param("itemID")
		case targetType == "OPEN_GRANT":
			target = c.Param("grant")
		case targetType == "OPEN_CLIENT":
			target = c.Param("client")
		}
		if id, err := strconv.ParseInt(target, 10, 64); err == nil && id > 0 {
			targetID = &id
		}
		code := c.GetString(operationErrorCodeKey)
		if code == "" {
			code = "REQUEST_FAILED"
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), time.Second)
		defer cancel()
		err := (system.OperationLogs{DB: service.DB}).RecordFailure(ctx, system.OperationLog{
			RequestID: c.Writer.Header().Get("X-Request-ID"), ActorID: actor.ID, OperationCode: operation, TargetType: targetType,
			TargetID: targetID, ErrorCode: &code, DurationMS: time.Since(start).Milliseconds(),
		})
		if err != nil {
			c.Set(operationAuditFailedKey, true)
		} else {
			invalidateWorkspace(c, operation, false)
		}
	})
}
