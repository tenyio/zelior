package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/system"
)

func registerPersonal(router *gin.Engine, s *auth.Service, u system.Users, origin string) {
	const prefs = "/api/v1/me/notifications"
	const devices = "/api/v1/me/devices"
	// @Summary 获取个人通知配置
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Produce json
	// @Success 200 {object} swaggerData{data=system.Preferences}
	// @Failure 401 {object} apiErrorResponse
	// @Failure 503 {object} apiErrorResponse
	// @Router /api/v1/me/notifications [get]
	router.GET(prefs, protect(s, func(c *gin.Context, a auth.Account, _ string) {
		data, err := u.Preferences(c.Request.Context(), a)
		if !userError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": data})
		}
	}))
	// @Summary 保存个人通知配置
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param body body system.PreferenceInput true "当前版本和通知渠道"
	// @Success 204 "保存成功"
	// @Failure 400,401,403,409,413,415,503 {object} apiErrorResponse
	// @Router /api/v1/me/notifications [put]
	router.PUT(prefs, protectWrite(s, system.PreferenceUpdate, "USER", func(c *gin.Context, a auth.Account, _ string) {
		var p system.PreferenceInput
		if !bindJSON(c, origin, &p) {
			return
		}
		err := u.SavePreferences(c.Request.Context(), a, c.Writer.Header().Get("X-Request-ID"), p)
		switch {
		case errors.Is(err, system.ErrPreferenceVersion):
			writeError(c, 409, "VERSION_CONFLICT", "通知配置已更新，请刷新后重试。")
		case errors.Is(err, system.ErrMailUnavailable):
			writeError(c, 400, "MAIL_UNAVAILABLE", "请先验证邮箱并确认系统已开启邮件通知。")
		case !userError(c, err):
			c.Status(http.StatusNoContent)
		}
	}))
	// @Summary 获取本人有效的登录设备
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Produce json
	// @Success 200 {object} swaggerData{data=[]system.LoginDevice}
	// @Failure 401,503 {object} apiErrorResponse
	// @Router /api/v1/me/devices [get]
	router.GET(devices, protect(s, func(c *gin.Context, a auth.Account, sid string) {
		data, err := u.Devices(c.Request.Context(), s, a, sid)
		if !userError(c, err) {
			c.JSON(200, gin.H{"data": data})
		}
	}))
	// @Summary 撤销本人其他设备的登录
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param id path string true "设备编号"
	// @Param body body object true "空对象"
	// @Success 204 "已撤销"
	// @Failure 400,401,403,404,413,415,503 {object} apiErrorResponse
	// @Router /api/v1/me/devices/{id} [delete]
	router.DELETE(devices+"/:id", protectWrite(s, system.DeviceRevoke, "LOGIN_DEVICE", func(c *gin.Context, a auth.Account, sid string) {
		if !bindJSON(c, origin, &struct{}{}) {
			return
		}
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			writeError(c, 400, "VALIDATION_FAILED", "设备编号无效")
			return
		}
		err = u.RevokeDevice(c.Request.Context(), s, a, c.Writer.Header().Get("X-Request-ID"), sid, id)
		if errors.Is(err, system.ErrDeviceMissing) {
			writeError(c, 404, "NOT_FOUND", "无法撤销当前设备或已失效的登录。")
			return
		}
		if !userError(c, err) {
			c.Status(204)
		}
	}))
}
