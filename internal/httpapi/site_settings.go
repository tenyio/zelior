package httpapi

import (
	"errors"
	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/system"
)

type testDelivery struct {
	// SMS requires a number. Email defaults to the saved SMTP sender.
	Destination string `json:"destination" binding:"max=254"`
	Version     int64  `json:"version" binding:"required,min=1"`
}
type phoneRequest struct {
	Phone string `json:"phone" binding:"required,max=32"`
}

func settingsError(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, system.ErrSettingFields):
		writeError(c, 400, "VALIDATION_FAILED", "请选择同一分组内的设置，且不要重复提交")
	case errors.Is(err, system.ErrSettingValue):
		writeError(c, 400, "INVALID_PARAMETER_VALUE", "请检查设置值的格式和允许范围")
	case errors.Is(err, system.ErrUIAppName):
		writeError(c, 400, "INVALID_PARAMETER_VALUE", "后台名称须为 1 至 40 个字符，首尾不能有空白")
	case errors.Is(err, system.ErrUIPageSize):
		writeError(c, 400, "INVALID_PARAMETER_VALUE", "每页条数须为 10、20、30、40 或 50")
	case errors.Is(err, system.ErrThemeConfig):
		writeError(c, 400, "INVALID_THEME_CONFIG", "请在主题设置中检查主题配置及字段格式")
	case errors.Is(err, system.ErrSettingNotFound):
		writeError(c, 404, "NOT_FOUND", "设置不存在")
	case errors.Is(err, system.ErrSettingVersion):
		writeError(c, 409, "VERSION_CONFLICT", "设置已更新，请重新加载后再试")
	case errors.Is(err, system.ErrNotifierAudit):
		c.Set(operationAuditFailedKey, true)
		writeError(c, 503, "NOTIFICATION_AUDIT_FAILED", "测试消息已提交，但审计记录保存失败，请勿重复发送。")
	case errors.Is(err, system.ErrStorageKey):
		writeError(c, 503, "STORAGE_KEY", "无法读取原通知凭据，请在通知设置中重新填写并保存。")
	case errors.Is(err, system.ErrNotification):
		writeError(c, 400, "INVALID_NOTIFICATION", "请检查渠道、收件地址和凭据。更换服务器、账号或提供商后需重新填写凭据。")
	case errors.Is(err, system.ErrDelivery):
		writeError(c, 503, "DELIVERY_FAILED", "发送失败，请检查通知服务配置、模板和收件地址")
	default:
		return emailError(c, err) || contentError(c, err)
	}
	return true
}
func registerSiteSettings(router *gin.Engine, s Services, origin string) {
	m := system.Content{DB: s.Users.DB, Storage: s.Storage}
	api := router.Group("/api/v1")
	// @Summary 查看附件设置
	// @Tags 系统设置
	// @Security BearerAuth
	// @Produce json
	// @Success 200 {object} swaggerData{data=system.UploadSettings} "操作成功"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "权限不足"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/settings/attachments [get]
	api.GET("/settings/attachments", protect(s.Auth, func(c *gin.Context, a auth.Account, _ string) {
		c.Header("Cache-Control", "no-store")
		data, err := m.UploadSettings(c.Request.Context(), a)
		if !settingsError(c, err) {
			c.JSON(200, gin.H{"data": data})
		}
	}))
	// @Summary 查看通知设置
	// @Tags 系统设置
	// @Security BearerAuth
	// @Produce json
	// @Success 200 {object} swaggerData{data=system.NotificationSettings} "操作成功"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "权限不足"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/settings/notifications [get]
	api.GET("/settings/notifications", protect(s.Auth, func(c *gin.Context, a auth.Account, _ string) {
		c.Header("Cache-Control", "no-store")
		data, err := s.Users.Notifications(c.Request.Context(), a)
		if !settingsError(c, err) {
			c.JSON(200, gin.H{"data": data})
		}
	}))
	// @Summary 查看个人上传和手机验证选项
	// @Tags 系统设置
	// @Security BearerAuth
	// @Produce json
	// @Success 200 {object} swaggerData{data=system.PersonalOptions} "操作成功"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "权限不足"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/me/attachment-options [get]
	api.GET("/me/attachment-options", protect(s.Auth, func(c *gin.Context, a auth.Account, _ string) {
		c.Header("Cache-Control", "no-store")
		data, err := m.PersonalOptions(c.Request.Context(), a)
		if !settingsError(c, err) {
			c.JSON(200, gin.H{"data": data})
		}
	}))
	// @Summary 保存附件设置
	// @Tags 系统设置
	// @Security BearerAuth
	// @Produce json
	// @Accept json
	// @Param body body system.UploadDefaults true "请求参数"
	// @Success 204 "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "权限不足"
	// @Failure 409 {object} apiErrorResponse "配置冲突"
	// @Failure 413 {object} apiErrorResponse "请求体过大"
	// @Failure 415 {object} apiErrorResponse "格式无效"
	// @Failure 429 {object} apiErrorResponse "请求频繁"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/settings/attachments [put]
	api.PUT("/settings/attachments", protectWrite(s.Auth, system.SettingsUpdate, "UPLOAD_DEFAULTS", func(c *gin.Context, a auth.Account, _ string) {
		var in system.UploadDefaults
		if !bindJSON(c, origin, &in) {
			return
		}
		ctx := c.Request.Context()
		req := c.Writer.Header().Get("X-Request-ID")
		if !settingsError(c, m.SaveDefaults(ctx, a, req, in)) {
			c.Status(204)
		}
	}))
	// @Summary 保存通知渠道
	// @Tags 系统设置
	// @Security BearerAuth
	// @Produce json
	// @Param channel path string true "渠道" Enums(email,sms)
	// @Accept json
	// @Param body body system.NotifierInput true "请求参数"
	// @Success 204 "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "权限不足"
	// @Failure 409 {object} apiErrorResponse "配置冲突"
	// @Failure 413 {object} apiErrorResponse "请求体过大"
	// @Failure 415 {object} apiErrorResponse "格式无效"
	// @Failure 429 {object} apiErrorResponse "请求频繁"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/settings/notifications/{channel} [put]
	api.PUT("/settings/notifications/:channel", protectWrite(s.Auth, system.SettingsUpdate, "NOTIFIER", func(c *gin.Context, a auth.Account, _ string) {
		var in system.NotifierInput
		if !bindJSON(c, origin, &in) {
			return
		}
		ctx := c.Request.Context()
		req := c.Writer.Header().Get("X-Request-ID")
		if !settingsError(c, s.Users.SaveNotifier(ctx, a, req, c.Param("channel"), in)) {
			c.Status(204)
		}
	}))
	// @Summary 测试已保存的通知渠道
	// @Tags 系统设置
	// @Security BearerAuth
	// @Produce json
	// @Param channel path string true "渠道" Enums(email,sms)
	// @Accept json
	// @Param body body testDelivery true "请求参数"
	// @Success 204 "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "权限不足"
	// @Failure 409 {object} apiErrorResponse "配置冲突"
	// @Failure 413 {object} apiErrorResponse "请求体过大"
	// @Failure 415 {object} apiErrorResponse "格式无效"
	// @Failure 429 {object} apiErrorResponse "请求频繁"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/settings/notifications/{channel}/test [post]
	api.POST("/settings/notifications/:channel/test", protectWrite(s.Auth, system.SettingsUpdate, "NOTIFIER_TEST_REQUEST", func(c *gin.Context, a auth.Account, _ string) {
		var in testDelivery
		if !bindJSON(c, origin, &in) {
			return
		}
		if c.Param("channel") == "sms" && in.Destination == "" {
			settingsError(c, system.ErrNotification)
			return
		}
		ctx := c.Request.Context()
		req := c.Writer.Header().Get("X-Request-ID")
		if !settingsError(c, s.Users.TestNotifier(ctx, a, req, c.Param("channel"), in.Destination, c.ClientIP(), in.Version)) {
			c.Status(204)
		}
	}))
	// @Summary 发送手机号绑定验证码
	// @Tags 系统设置
	// @Security BearerAuth
	// @Produce json
	// @Accept json
	// @Param body body phoneRequest true "请求参数"
	// @Success 204 "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "权限不足"
	// @Failure 409 {object} apiErrorResponse "配置冲突"
	// @Failure 413 {object} apiErrorResponse "请求体过大"
	// @Failure 415 {object} apiErrorResponse "格式无效"
	// @Failure 429 {object} apiErrorResponse "请求频繁"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/me/phone-code [post]
	api.POST("/me/phone-code", protect(s.Auth, func(c *gin.Context, a auth.Account, _ string) {
		var in phoneRequest
		if !bindJSON(c, origin, &in) {
			return
		}
		ctx := c.Request.Context()

		err := s.Users.IssuePhone(ctx, a, in.Phone, c.ClientIP())
		switch {
		case errors.Is(err, system.ErrStorageKey):
			writeError(c, 503, "STORAGE_KEY", "短信服务暂不可用，请稍后重试或联系管理员。")
		case errors.Is(err, system.ErrDelivery):
			emailError(c, err)
		case errors.Is(err, system.ErrNotification):
			writeError(c, 400, "INVALID_NOTIFICATION", "请检查手机号和区号。")
		default:
			if !settingsError(c, err) {
				c.Status(204)
			}
		}
	}))
}
