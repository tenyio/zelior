package httpapi

import (
	"encoding/json"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/system"
)

type themeConfigRequest struct {
	Version *int64          `json:"version" binding:"required,min=0"`
	Value   json.RawMessage `json:"value" binding:"required" swaggertype:"object"`
}

type homeSwitchRequest struct {
	Version int64 `json:"version" binding:"required,min=1"`
	Enabled *bool `json:"enabled" binding:"required"`
}

func registerThemeConfig(router *gin.Engine, s Services, origin string) {
	const path = "/api/v1/settings/themes/:scope"
	// @Summary 查看已保存的主题配置
	// @Tags 系统设置
	// @Security BearerAuth
	// @Produce json
	// @Param scope path string true "主题范围" Enums(home,console,brand,site)
	// @Success 200 {object} swaggerData{data=system.ThemeConfig} "未配置时 value 为 null"
	// @Failure 400 {object} apiErrorResponse "配置无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "权限不足"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/settings/themes/{scope} [get]
	router.GET(path, protect(s.Auth, func(c *gin.Context, a auth.Account, _ string) {
		c.Header("Cache-Control", "no-store")
		data, err := s.Settings.ThemeConfig(c.Request.Context(), a, c.Param("scope"))
		if !settingsError(c, err) {
			c.JSON(200, gin.H{"data": data})
		}
	}))
	// @Summary 保存主题配置
	// @Tags 系统设置
	// @Security BearerAuth
	// @Produce json
	// @Accept json
	// @Param scope path string true "主题范围" Enums(home,console,brand,site)
	// @Param body body themeConfigRequest true "当前版本与完整主题"
	// @Success 200 {object} swaggerData{data=system.ThemeConfig} "保存成功"
	// @Failure 400 {object} apiErrorResponse "配置无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "权限不足"
	// @Failure 409 {object} apiErrorResponse "版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体过大"
	// @Failure 415 {object} apiErrorResponse "格式无效"
	// @Failure 429 {object} apiErrorResponse "请求频繁"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/settings/themes/{scope} [put]
	router.PUT(path, protectWrite(s.Auth, system.SettingsUpdate, "CONFIG", func(c *gin.Context, a auth.Account, _ string) {
		var input themeConfigRequest
		if !bindJSONLimit(c, origin, &input, 128*1024) {
			return
		}
		data, err := s.Settings.SaveThemeConfig(c.Request.Context(), a, c.Writer.Header().Get("X-Request-ID"), c.Param("scope"), *input.Version, input.Value)
		if !settingsError(c, err) {
			if c.Param("scope") == "home" {
				s.Auth.NotifyAccessChanges(c.Request.Context())
			}
			c.JSON(200, gin.H{"data": data})
		}
	}))
	// @Summary 仅切换已配置首页的启用状态
	// @Tags 系统设置
	// @Security BearerAuth
	// @Produce json
	// @Accept json
	// @Param body body homeSwitchRequest true "当前首页版本与开关"
	// @Success 200 {object} swaggerData{data=system.ThemeConfig} "保存成功"
	// @Failure 400 {object} apiErrorResponse "配置无效或尚未保存主题"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "权限不足"
	// @Failure 409 {object} apiErrorResponse "版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体过大"
	// @Failure 415 {object} apiErrorResponse "格式无效"
	// @Failure 429 {object} apiErrorResponse "请求频繁"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/settings/themes/home [patch]
	router.PATCH("/api/v1/settings/themes/home", protectWrite(s.Auth, system.SettingsUpdate, "CONFIG", func(c *gin.Context, a auth.Account, _ string) {
		var input homeSwitchRequest
		if !bindJSON(c, origin, &input) {
			return
		}
		data, err := s.Settings.SetHomeEnabled(c.Request.Context(), a, c.Writer.Header().Get("X-Request-ID"), input.Version, *input.Enabled)
		if !settingsError(c, err) {
			s.Auth.NotifyAccessChanges(c.Request.Context())
			c.JSON(200, gin.H{"data": data})
		}
	}))
}
