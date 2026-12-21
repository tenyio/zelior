package httpapi

import (
	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/system"
)

type settingsRequest struct {
	Changes []system.SettingChange `json:"changes" binding:"required,min=1,max=11,dive"`
}

func registerBuiltinSettings(router *gin.Engine, s Services, origin string) {
	const path = "/api/v1/settings/parameters"
	// @Summary 读取系统内置设置
	// @Tags 系统设置
	// @Security BearerAuth
	// @Produce json
	// @Success 200 {object} swaggerData{data=[]system.Parameter} "系统设置"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "权限不足"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/settings/parameters [get]
	router.GET(path, protect(s.Auth, func(c *gin.Context, a auth.Account, _ string) {
		c.Header("Cache-Control", "no-store")
		data, err := s.Parameters.Settings(c.Request.Context(), a)
		if !parameterError(c, err) {
			c.JSON(200, gin.H{"data": data})
		}
	}))
	// @Summary 同一分组的设置一并保存
	// @Tags 系统设置
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param body body settingsRequest true "变更的字段、值和版本"
	// @Success 200 {object} swaggerData{data=[]system.Parameter} "已提交的字段"
	// @Failure 400 {object} apiErrorResponse "设置无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "权限不足"
	// @Failure 404 {object} apiErrorResponse "设置不存在"
	// @Failure 409 {object} apiErrorResponse "版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体过大"
	// @Failure 415 {object} apiErrorResponse "格式无效"
	// @Failure 429 {object} apiErrorResponse "请求频繁"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/settings/parameters [put]
	router.PUT(path, protectWrite(s.Auth, system.ParameterUpdate, "PARAMETER", func(c *gin.Context, a auth.Account, _ string) {
		var input settingsRequest
		if !bindJSONLimit(c, origin, &input, parameterBodyLimit) {
			return
		}
		data, err := s.Parameters.SaveSettings(c.Request.Context(), a, c.Writer.Header().Get("X-Request-ID"), input.Changes)
		if !parameterError(c, err) {
			c.JSON(200, gin.H{"data": data})
		}
	}))
}
