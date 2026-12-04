package httpapi

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/monitor"
)

func RegisterMonitor(router *gin.Engine, service *auth.Service, process monitor.Monitor) {
	// @Summary 查询服务与后台任务状态
	// @Tags 服务监控
	// @Description 所需权限：system:monitor:read
	// @Security BearerAuth
	// @Produce json
	// @Success 200 {object} swaggerData{data=monitor.Snapshot} "操作成功"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/system/monitor [get]
	router.GET("/api/v1/system/monitor", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		ctx := c.Request.Context()
		err := service.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			return auth.Authorize(tx, account, monitor.Read)
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		switch {
		case errors.Is(err, auth.ErrSession):
			unauthorized(c)
		case errors.Is(err, auth.ErrForbidden):
			writeError(c, http.StatusForbidden, "FORBIDDEN", "没有查看服务监控的权限")
		case err != nil:
			unavailable(c)
		default:
			c.JSON(http.StatusOK, gin.H{"data": process.Snapshot(ctx)})
		}
	}))
}
