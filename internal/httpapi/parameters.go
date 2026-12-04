package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/system"
)

const parameterBodyLimit = 64 * 1024

type parameterCreateRequest struct {
	Key         string  `json:"key" binding:"required"`
	ValueType   string  `json:"value_type" binding:"required" enums:"STRING,INTEGER,BOOLEAN,JSON"`
	Value       *string `json:"value" binding:"required"`
	Description string  `json:"description"`
}

type parameterUpdateRequest struct {
	Version     int64           `json:"version" binding:"required,min=1"`
	Key         json.RawMessage `json:"key" swaggerignore:"true"`
	ValueType   json.RawMessage `json:"value_type" swaggerignore:"true"`
	Required    json.RawMessage `json:"required" swaggerignore:"true"`
	Value       json.RawMessage `json:"value" swaggertype:"string"`
	Description json.RawMessage `json:"description" swaggertype:"string"`
}

func RegisterParameters(router *gin.Engine, service *auth.Service, parameters system.Parameters, origin string) {
	routes := router.Group("/api/v1/parameters")
	// @Summary 查询参数列表
	// @Tags 参数管理
	// @Description 所需权限：system:parameter:list
	// @Security BearerAuth
	// @Produce json
	// @Param page query integer false "页码" default(1) minimum(1) maximum(1000000)
	// @Param page_size query integer false "每页记录数" default(20) minimum(1) maximum(100)
	// @Param keyword query string false "搜索关键词"
	// @Param value_type query string false "参数值类型" Enums(STRING,INTEGER,BOOLEAN,JSON)
	// @Success 200 {object} swaggerPage{data=[]system.Parameter} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/parameters [get]
	routes.GET("", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		page, pageErr := strconv.Atoi(c.DefaultQuery("page", "1"))
		size, sizeErr := strconv.Atoi(c.DefaultQuery("page_size", "20"))
		keyword, valueType := strings.TrimSpace(c.Query("keyword")), c.Query("value_type")
		if pageErr != nil || sizeErr != nil || page < 1 || page > 1_000_000 || size < 1 || size > 100 ||
			!validLogFilter(keyword, 100) || (valueType != "" && !system.IsParameterType(valueType)) {
			parameterError(c, system.ErrParameterFields)
			return
		}
		rows, total, err := parameters.List(c.Request.Context(), account, system.ParameterQuery{
			Page: page, Size: size, Keyword: keyword, ValueType: valueType,
		})
		if !parameterError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": rows, "total": total, "page": page, "page_size": size})
		}
	}))
	// @Summary 获取参数详情
	// @Tags 参数管理
	// @Description 所需权限：system:parameter:read
	// @Security BearerAuth
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Success 200 {object} swaggerData{data=system.Parameter} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/parameters/{id} [get]
	routes.GET("/:id", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		id, ok := parameterID(c)
		if !ok {
			return
		}
		row, err := parameters.Get(c.Request.Context(), account, id)
		if !parameterError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
	// @Summary 新增参数
	// @Tags 参数管理
	// @Description 所需权限：system:parameter:create
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param body body parameterCreateRequest true "请求数据"
	// @Success 201 {object} swaggerData{data=system.Parameter} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/parameters [post]
	routes.POST("", protectWrite(service, system.ParameterCreate, "PARAMETER", func(c *gin.Context, account auth.Account, _ string) {
		var input parameterCreateRequest
		if !bindJSONLimit(c, origin, &input, parameterBodyLimit) {
			return
		}
		row, err := parameters.Create(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), system.Parameter{
			Key: strings.TrimSpace(input.Key), ValueType: input.ValueType, Value: *input.Value, Description: strings.TrimSpace(input.Description),
		})
		if !parameterError(c, err) {
			c.JSON(http.StatusCreated, gin.H{"data": row})
		}
	}))
	// @Summary 更新参数
	// @Tags 参数管理
	// @Description 所需权限：system:parameter:update
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Param body body parameterUpdateRequest true "请求数据"
	// @Success 200 {object} swaggerData{data=system.Parameter} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/parameters/{id} [patch]
	routes.PATCH("/:id", protectWrite(service, system.ParameterUpdate, "PARAMETER", func(c *gin.Context, account auth.Account, _ string) {
		id, ok := parameterID(c)
		if !ok {
			return
		}
		var input parameterUpdateRequest
		if !bindJSONLimit(c, origin, &input, parameterBodyLimit) {
			return
		}
		if len(input.Key) != 0 || len(input.ValueType) != 0 || len(input.Required) != 0 {
			writeError(c, http.StatusBadRequest, "PARAMETER_FIELDS_IMMUTABLE", "参数键、类型及必需标记创建后固定")
			return
		}
		patch := system.ParameterPatch{Version: input.Version}
		if len(input.Value) != 0 && (json.Unmarshal(input.Value, &patch.Value) != nil || patch.Value == nil) ||
			len(input.Description) != 0 && (json.Unmarshal(input.Description, &patch.Description) != nil || patch.Description == nil) ||
			patch.Value == nil && patch.Description == nil {
			parameterError(c, system.ErrParameterFields)
			return
		}
		if patch.Description != nil {
			*patch.Description = strings.TrimSpace(*patch.Description)
		}
		row, err := parameters.Update(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), id, patch)
		if !parameterError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
	// @Summary 删除参数
	// @Tags 参数管理
	// @Description 所需权限：system:parameter:delete
	// @Security BearerAuth
	// @Param id path string true "资源 ID"
	// @Param version query integer true "当前记录版本" minimum(1)
	// @Success 204 "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/parameters/{id} [delete]
	routes.DELETE("/:id", protectWrite(service, system.ParameterDelete, "PARAMETER", func(c *gin.Context, account auth.Account, _ string) {
		id, ok := parameterID(c)
		if !ok {
			return
		}
		version, err := strconv.ParseInt(c.Query("version"), 10, 64)
		if err != nil || version < 1 {
			parameterError(c, system.ErrParameterFields)
			return
		}
		if !parameterError(c, parameters.Delete(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), id, version)) {
			c.Status(http.StatusNoContent)
		}
	}))
}

func parameterID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		parameterError(c, system.ErrParameterFields)
		return 0, false
	}
	return id, true
}

func parameterError(c *gin.Context, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, auth.ErrSession):
		unauthorized(c)
	case errors.Is(err, auth.ErrForbidden):
		writeError(c, http.StatusForbidden, "FORBIDDEN", "没有执行该操作的权限")
	case errors.Is(err, system.ErrParameterFields):
		writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "参数字段不符合要求")
	case errors.Is(err, system.ErrParameterValue):
		writeError(c, http.StatusBadRequest, "INVALID_PARAMETER_VALUE", "参数值格式与类型不匹配，或超过 4096 字符")
	case errors.Is(err, system.ErrUIAppName):
		writeError(c, http.StatusBadRequest, "INVALID_PARAMETER_VALUE", "后台名称须为 1 至 40 个字符，首尾不能有空白")
	case errors.Is(err, system.ErrUIPageSize):
		writeError(c, http.StatusBadRequest, "INVALID_PARAMETER_VALUE", "每页条数须为 10、20、30、40 或 50")
	case errors.Is(err, system.ErrInitialPasswordValue):
		writeError(c, http.StatusBadRequest, "INVALID_PARAMETER_VALUE", "初始密码须为 10 至 128 个字符，首尾不能有空白，也不能包含控制字符")
	case errors.Is(err, system.ErrParameterNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "参数不存在")
	case errors.Is(err, system.ErrParameterKey):
		writeError(c, http.StatusConflict, "DUPLICATE_PARAMETER_KEY", "参数键已存在")
	case errors.Is(err, system.ErrParameterVersion):
		writeError(c, http.StatusConflict, "VERSION_CONFLICT", "参数已被更新，请刷新列表后重试")
	case errors.Is(err, system.ErrParameterRequired):
		writeError(c, http.StatusConflict, "PARAMETER_REQUIRED", "系统必需参数无法删除")
	default:
		unavailable(c)
	}
	return true
}
