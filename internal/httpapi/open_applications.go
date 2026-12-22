package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/openplatform"
)

type openApplications struct {
	registry openplatform.Registry
	origin   string
}

func registerOpenApplications(router *gin.Engine, service *auth.Service, registry openplatform.Registry, origin string) {
	h := openApplications{registry: registry, origin: origin}
	g := router.Group("/api/v1/open-applications")
	g.GET("", protect(service, h.list))
	g.POST("", protectWrite(service, openplatform.SaveApplicationOperation, "OPEN_APPLICATION", h.saveApplication))
	g.PUT("/:id", protectWrite(service, openplatform.SaveApplicationOperation, "OPEN_APPLICATION", h.saveApplication))
	g.DELETE("/:id", protectWrite(service, openplatform.DeleteApplicationOperation, "OPEN_APPLICATION", h.deleteApplication))
	g.POST("/:id/clients", protectWrite(service, openplatform.SaveClientOperation, "OPEN_CLIENT", h.saveClient))
	g.PUT("/:id/clients/:client", protectWrite(service, openplatform.SaveClientOperation, "OPEN_CLIENT", h.saveClient))
	g.DELETE("/:id/clients/:client", protectWrite(service, openplatform.DeleteClientOperation, "OPEN_CLIENT", h.deleteClient))
	g.POST("/:id/clients/:client/rotate", protectWrite(service, openplatform.RotateClientOperation, "OPEN_CLIENT", h.rotate))
	g.GET("/clients/:client/grants", protect(service, h.grants))
	g.DELETE("/clients/:client/grants/:grant", protectWrite(service, openplatform.RevokeGrantOperation, "OPEN_GRANT", h.revoke))
}

// @Summary 查询开放平台应用
// @Tags 开放平台管理
// @Security BearerAuth
// @Success 200 {object} swaggerPage{data=[]openplatform.Application}
// @Router /api/v1/open-applications [get]
func (h openApplications) list(c *gin.Context, actor auth.Account, _ string) {
	page, pageErr := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, sizeErr := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	keyword, status := strings.TrimSpace(c.Query("keyword")), c.Query("status")
	if pageErr != nil || sizeErr != nil || page < 1 || page > 1_000_000 || size < 1 || size > 50 ||
		!utf8.ValidString(keyword) || utf8.RuneCountInString(keyword) > 100 || strings.ContainsRune(keyword, 0) ||
		(status != "" && status != "ENABLED" && status != "DISABLED") {
		openAdminResponse(c, http.StatusBadRequest, nil, openplatform.ErrInvalid)
		return
	}
	rows, total, err := h.registry.List(c.Request.Context(), actor, page, size, keyword, status)
	if err != nil {
		openAdminResponse(c, http.StatusOK, nil, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": rows, "total": total, "page": page, "page_size": size})
}

// @Summary 保存开放平台应用
// @Tags 开放平台管理
// @Security BearerAuth
// @Param body body openplatform.ApplicationInput true "应用配置"
// @Success 200 {object} swaggerData{data=openplatform.Application}
// @Router /api/v1/open-applications [post]
// @Router /api/v1/open-applications/{id} [put]
func (h openApplications) saveApplication(c *gin.Context, actor auth.Account, _ string) {
	id, ok := openID(c, c.Param("id"), true)
	var input openplatform.ApplicationInput
	if !ok || !bindJSON(c, h.origin, &input) {
		return
	}
	row, err := h.registry.SaveApplication(c.Request.Context(), openAudit(c, actor), id, input)
	openAdminResponse(c, http.StatusOK, row, err)
}

// @Summary 级联删除开放平台应用
// @Tags 开放平台管理
// @Security BearerAuth
// @Param id path string true "应用 ID"
// @Param version query integer true "应用版本" minimum(1)
// @Success 204
// @Failure 400 {object} apiErrorResponse
// @Failure 401 {object} apiErrorResponse
// @Failure 403 {object} apiErrorResponse
// @Failure 404 {object} apiErrorResponse
// @Failure 409 {object} apiErrorResponse
// @Router /api/v1/open-applications/{id} [delete]
func (h openApplications) deleteApplication(c *gin.Context, actor auth.Account, _ string) {
	if !h.allowMutationOrigin(c) {
		return
	}
	id, ok := openID(c, c.Param("id"), false)
	if !ok {
		return
	}
	version, err := strconv.ParseInt(c.Query("version"), 10, 64)
	if err != nil || version < 1 {
		writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "应用版本不符合要求")
		return
	}
	err = h.registry.DeleteApplication(c.Request.Context(), openAudit(c, actor), id, version)
	openAdminResponse(c, http.StatusNoContent, nil, err)
}

// @Summary 保存开放平台客户端
// @Tags 开放平台管理
// @Security BearerAuth
// @Param body body openplatform.ClientChange true "客户端配置"
// @Success 200 {object} swaggerData{data=openplatform.ClientResult}
// @Router /api/v1/open-applications/{id}/clients [post]
// @Router /api/v1/open-applications/{id}/clients/{client} [put]
func (h openApplications) saveClient(c *gin.Context, actor auth.Account, _ string) {
	id, ok := openID(c, c.Param("id"), false)
	if !ok {
		return
	}
	client, ok := openID(c, c.Param("client"), true)
	var input openplatform.ClientChange
	if !ok || !bindJSONLimit(c, h.origin, &input, 24*1024) {
		return
	}
	row, err := h.registry.SaveClient(c.Request.Context(), openAudit(c, actor), id, client, input)
	openAdminResponse(c, http.StatusOK, row, err)
}

// @Summary 删除单个开放平台客户端及其授权
// @Tags 开放平台管理
// @Security BearerAuth
// @Param id path string true "应用 ID"
// @Param client path string true "客户端记录 ID"
// @Param version query integer true "客户端版本" minimum(1)
// @Success 204
// @Failure 400 {object} apiErrorResponse
// @Failure 401 {object} apiErrorResponse
// @Failure 403 {object} apiErrorResponse
// @Failure 404 {object} apiErrorResponse
// @Failure 409 {object} apiErrorResponse
// @Failure 503 {object} apiErrorResponse
// @Router /api/v1/open-applications/{id}/clients/{client} [delete]
func (h openApplications) deleteClient(c *gin.Context, actor auth.Account, _ string) {
	if !h.allowMutationOrigin(c) {
		return
	}
	appID, ok := openID(c, c.Param("id"), false)
	if !ok {
		return
	}
	clientID, ok := openID(c, c.Param("client"), false)
	if !ok {
		return
	}
	version, err := strconv.ParseInt(c.Query("version"), 10, 64)
	if err != nil || version < 1 {
		writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "客户端版本不符合要求")
		return
	}
	err = h.registry.DeleteClient(c.Request.Context(), openAudit(c, actor), appID, clientID, version)
	openAdminResponse(c, http.StatusNoContent, nil, err)
}

// @Summary 轮换 Web 客户端密钥
// @Tags 开放平台管理
// @Security BearerAuth
// @Success 200 {object} swaggerData{data=openplatform.ClientResult}
// @Router /api/v1/open-applications/{id}/clients/{client}/rotate [post]
func (h openApplications) rotate(c *gin.Context, actor auth.Account, _ string) {
	id, ok := openID(c, c.Param("id"), false)
	if !ok {
		return
	}
	client, ok := openID(c, c.Param("client"), false)
	var input struct {
		Version int64 `json:"version" binding:"required"`
	}
	if !ok || !bindJSON(c, h.origin, &input) {
		return
	}
	row, err := h.registry.Rotate(c.Request.Context(), openAudit(c, actor), id, client, input.Version)
	openAdminResponse(c, http.StatusOK, row, err)
}

// @Summary 查询客户端授权会话
// @Tags 开放平台管理
// @Security BearerAuth
// @Success 200 {object} swaggerData{data=[]openplatform.GrantView}
// @Router /api/v1/open-applications/clients/{client}/grants [get]
func (h openApplications) grants(c *gin.Context, actor auth.Account, _ string) {
	client, ok := openID(c, c.Param("client"), false)
	if !ok {
		return
	}
	after, ok := openID(c, c.Query("after"), true)
	if !ok {
		return
	}
	rows, err := h.registry.Grants(c.Request.Context(), actor, client, after)
	openAdminResponse(c, http.StatusOK, rows, err)
}

// @Summary 撤销客户端授权会话
// @Tags 开放平台管理
// @Security BearerAuth
// @Success 204
// @Router /api/v1/open-applications/clients/{client}/grants/{grant} [delete]
func (h openApplications) revoke(c *gin.Context, actor auth.Account, _ string) {
	if !h.allowMutationOrigin(c) {
		return
	}
	client, ok := openID(c, c.Param("client"), false)
	if !ok {
		return
	}
	grant, ok := openID(c, c.Param("grant"), false)
	if !ok {
		return
	}
	err := h.registry.RevokeGrant(c.Request.Context(), openAudit(c, actor), client, grant)
	openAdminResponse(c, http.StatusNoContent, nil, err)
}

func (h openApplications) allowMutationOrigin(c *gin.Context) bool {
	if value := c.GetHeader("Origin"); value != "" && !sameOrigin(value, h.origin) {
		writeError(c, http.StatusForbidden, "ORIGIN_DENIED", "请求来源不受信任")
		return false
	}
	return true
}

func openID(c *gin.Context, value string, empty bool) (int64, bool) {
	if empty && value == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 1 {
		writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "标识格式不符合要求")
		return 0, false
	}
	return id, true
}

func openAudit(c *gin.Context, actor auth.Account) openplatform.Audit {
	return openplatform.Audit{Actor: actor, RequestID: c.Writer.Header().Get("X-Request-ID")}
}

func openAdminResponse(c *gin.Context, status int, data any, err error) {
	switch {
	case errors.Is(err, auth.ErrForbidden):
		writeError(c, http.StatusForbidden, "FORBIDDEN", "仅超级管理员可管理开放平台应用")
	case errors.Is(err, openplatform.ErrInvalid):
		writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "请检查名称、回调地址、来源或授权范围")
	case errors.Is(err, openplatform.ErrNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "记录不存在")
	case errors.Is(err, openplatform.ErrConflict):
		writeError(c, http.StatusConflict, "CONFLICT", "名称重复或记录已更新，请刷新后重试")
	case err != nil:
		unavailable(c)
	case status == http.StatusNoContent:
		c.Status(status)
	default:
		c.JSON(status, gin.H{"data": data})
	}
}
