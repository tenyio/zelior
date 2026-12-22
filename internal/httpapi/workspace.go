package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/core/cache"
	"zelior/internal/system"
)

const statsBackendKey = "workspace.stats.backend"

func invalidateWorkspace(c *gin.Context, operation string, success bool) {
	if b, ok := c.Get(statsBackendKey); ok {
		system.InvalidateWorkspaceStats(c.Request.Context(), b.(cache.Backend), operation, success)
	}
}

func registerWorkspace(router *gin.Engine, service *auth.Service, users system.Users, origin string) {
	const path = "/api/v1/me/workspace"
	// @Summary 读取有权查看的仪表盘统计
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Produce json
	// @Param widgets query string false "逗号分隔的 users、roles、attachments、logs，默认全部"
	// @Success 200 {object} swaggerData{data=system.WorkspaceStats} "仅返回有权查看的总数"
	// @Failure 400 {object} apiErrorResponse "统计项无效"
	// @Failure 401 {object} apiErrorResponse "会话过期"
	// @Failure 403 {object} apiErrorResponse "无控制台权限"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/me/workspace/stats [get]
	router.GET(path+"/stats", protect(service, func(c *gin.Context, actor auth.Account, _ string) {
		c.Header("Cache-Control", "no-store")
		data, err := users.WorkspaceStats(c.Request.Context(), actor, c.Query("widgets"))
		if errors.Is(err, system.ErrWorkspaceStats) {
			writeError(c, 400, "VALIDATION_FAILED", "仪表盘统计项无效")
		} else if !userError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": data})
		}
	}))
	// @Summary 获取本人的仪表盘布局
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Produce json
	// @Success 200 {object} swaggerData{data=system.WorkspaceLayouts} "按当前页面权限过滤"
	// @Failure 401 {object} apiErrorResponse "会话过期"
	// @Failure 403 {object} apiErrorResponse "无控制台权限"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/me/workspace [get]
	router.GET(path, protect(service, func(c *gin.Context, actor auth.Account, _ string) {
		data, err := users.Workspace(c.Request.Context(), actor)
		if !userError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": data})
		}
	}))
	// @Summary 保存本人仪表盘变更的桌面端、平板端或手机端布局
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param body body system.WorkspacePatch true "首次保存使用版本 0，省略的设备保持不变"
	// @Success 200 {object} swaggerData{data=system.WorkspaceLayouts} "保存后的布局"
	// @Failure 400 {object} apiErrorResponse "布局参数无效"
	// @Failure 401 {object} apiErrorResponse "会话过期"
	// @Failure 403 {object} apiErrorResponse "无控制台或部件权限，或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "布局版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/me/workspace [patch]
	router.PATCH(path, protectWrite(service, system.WorkspaceUpdate, "USER", func(c *gin.Context, actor auth.Account, _ string) {
		var input system.WorkspacePatch
		if !bindJSON(c, origin, &input) {
			return
		}
		data, err := users.UpdateWorkspace(c.Request.Context(), actor, c.Writer.Header().Get("X-Request-ID"), input)
		switch {
		case errors.Is(err, system.ErrWorkspaceLayout):
			writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "仪表盘部件或布局配置无效")
		case errors.Is(err, system.ErrWorkspaceVersion):
			writeError(c, http.StatusConflict, "VERSION_CONFLICT", "此布局已在另一处更新，请重新加载最新布局后再编辑。")
		case !userError(c, err):
			c.JSON(http.StatusOK, gin.H{"data": data})
		}
	}))
}
