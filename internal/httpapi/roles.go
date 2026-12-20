package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/system"
)

type roleCreateRequest struct {
	DisallowConsole bool   `json:"disallow_console"`
	Code            string `json:"code" binding:"required,max=64"`
	Name            string `json:"name" binding:"required,max=100"`
	Status          string `json:"status" binding:"omitempty,oneof=ENABLED DISABLED" enums:"ENABLED,DISABLED"`
}

type roleUpdateRequest struct {
	Version int64           `json:"version" binding:"required,min=1"`
	Code    json.RawMessage `json:"code" swaggerignore:"true"`
	Name    json.RawMessage `json:"name" swaggertype:"string"`
	Status  json.RawMessage `json:"status" swaggertype:"string" enums:"ENABLED,DISABLED"`
}

type rolePermissionAssignmentRequest struct {
	DisallowConsole *bool `json:"disallow_console"`
	Version         int64 `json:"version" binding:"required,min=1"`
	// An empty array removes all assignments.
	PermissionCodes []string `json:"permission_codes" binding:"required"`
}

func RegisterRoles(router *gin.Engine, service *auth.Service, roles system.Roles, origin string) {
	routes := router.Group("/api/v1/roles")
	// @Summary 查询角色列表
	// @Tags 角色管理
	// @Description 所需权限：system:role:list
	// @Security BearerAuth
	// @Produce json
	// @Param page query integer false "页码" default(1) minimum(1) maximum(1000000)
	// @Param page_size query integer false "每页记录数" default(20) minimum(1) maximum(100)
	// @Param keyword query string false "搜索关键词"
	// @Param status query string false "状态" Enums(ENABLED,DISABLED)
	// @Success 200 {object} swaggerPage{data=[]system.Role} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/roles [get]
	routes.GET("", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		page, pageErr := strconv.Atoi(c.DefaultQuery("page", "1"))
		size, sizeErr := strconv.Atoi(c.DefaultQuery("page_size", "20"))
		keyword, status := strings.TrimSpace(c.Query("keyword")), c.Query("status")
		if pageErr != nil || sizeErr != nil || page < 1 || page > 1_000_000 || size < 1 || size > 100 ||
			!utf8.ValidString(keyword) || utf8.RuneCountInString(keyword) > 100 || strings.ContainsRune(keyword, 0) ||
			(status != "" && status != "ENABLED" && status != "DISABLED") {
			invalidRole(c)
			return
		}
		rows, total, err := roles.List(c.Request.Context(), account, system.RoleListQuery{
			Page: page, Size: size, Keyword: keyword, Status: status,
		})
		if !roleError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": rows, "total": total, "page": page, "page_size": size})
		}
	}))
	// @Summary 获取角色详情
	// @Tags 角色管理
	// @Description 所需权限：system:role:read
	// @Security BearerAuth
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Success 200 {object} swaggerData{data=system.Role} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/roles/{id} [get]
	routes.GET("/:id", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidRole(c)
			return
		}
		row, err := roles.Get(c.Request.Context(), account, id)
		if !roleError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
	// @Summary 新增角色
	// @Tags 角色管理
	// @Description 所需权限：system:role:create
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param body body roleCreateRequest true "请求数据"
	// @Success 201 {object} swaggerData{data=system.Role} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/roles [post]
	routes.POST("", protectWrite(service, system.RoleCreate, "ROLE", func(c *gin.Context, account auth.Account, _ string) {
		var input roleCreateRequest
		if !bindJSON(c, origin, &input) {
			return
		}
		input.Code = strings.TrimSpace(input.Code)
		input.Name = strings.TrimSpace(input.Name)
		if input.Code == "" || input.Name == "" || strings.ContainsRune(input.Code, 0) || strings.ContainsRune(input.Name, 0) {
			invalidRole(c)
			return
		}
		if input.Status == "" {
			input.Status = "ENABLED"
		}
		row, err := roles.Create(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"),
			system.Role{Code: input.Code, Name: input.Name, Status: input.Status, DisallowConsole: input.DisallowConsole})
		if !roleError(c, err) {
			c.JSON(http.StatusCreated, gin.H{"data": row})
		}
	}))
	// @Summary 更新角色
	// @Tags 角色管理
	// @Description 所需权限：system:role:update
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Param body body roleUpdateRequest true "请求数据"
	// @Success 200 {object} swaggerData{data=system.Role} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/roles/{id} [patch]
	routes.PATCH("/:id", protectWrite(service, system.RoleUpdate, "ROLE", func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidRole(c)
			return
		}
		var input roleUpdateRequest
		if !bindJSON(c, origin, &input) {
			return
		}
		if len(input.Code) != 0 {
			writeError(c, http.StatusBadRequest, "ROLE_CODE_IMMUTABLE", "角色编码创建后不能修改")
			return
		}
		patch := system.RolePatch{Version: input.Version}
		if len(input.Name) != 0 {
			var name string
			if json.Unmarshal(input.Name, &name) != nil || utf8.RuneCountInString(name) > 100 || strings.ContainsRune(name, 0) {
				invalidRole(c)
				return
			}
			name = strings.TrimSpace(name)
			if name == "" {
				invalidRole(c)
				return
			}
			patch.Name = &name
		}
		if len(input.Status) != 0 {
			var status string
			if json.Unmarshal(input.Status, &status) != nil || (status != "ENABLED" && status != "DISABLED") {
				invalidRole(c)
				return
			}
			patch.Status = &status
		}
		if patch.Name == nil && patch.Status == nil {
			invalidRole(c)
			return
		}
		row, err := roles.Update(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), id, patch)
		if !roleError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
	// @Summary 删除角色
	// @Tags 角色管理
	// @Description 所需权限：system:role:delete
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
	// @Router /api/v1/roles/{id} [delete]
	routes.DELETE("/:id", protectWrite(service, system.RoleDelete, "ROLE", func(c *gin.Context, account auth.Account, _ string) {
		id, idErr := strconv.ParseInt(c.Param("id"), 10, 64)
		version, versionErr := strconv.ParseInt(c.Query("version"), 10, 64)
		if idErr != nil || versionErr != nil || id < 1 || version < 1 {
			invalidRole(c)
			return
		}
		if !roleError(c, roles.Delete(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), id, version)) {
			c.Status(http.StatusNoContent)
		}
	}))
	// @Summary 查询角色权限
	// @Tags 角色管理
	// @Description 所需权限：system:role:grant
	// @Security BearerAuth
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Success 200 {object} swaggerData{data=system.RolePermissionSelection} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/roles/{id}/permissions [get]
	routes.GET("/:id/permissions", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidRole(c)
			return
		}
		selection, err := roles.PermissionSelection(c.Request.Context(), account, id)
		if !roleError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": selection})
		}
	}))
	// @Summary 替换角色权限
	// @Tags 角色管理
	// @Description 所需权限：system:role:grant
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Param body body rolePermissionAssignmentRequest true "请求数据"
	// @Success 200 {object} swaggerData{data=system.Role} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/roles/{id}/permissions [put]
	routes.PUT("/:id/permissions", protectWrite(service, system.RoleGrant, "ROLE", func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidRole(c)
			return
		}
		var input rolePermissionAssignmentRequest
		if !bindJSONLimit(c, origin, &input, maxAssignmentBody) {
			return
		}
		row, err := roles.ReplacePermissions(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), id, input.Version, input.PermissionCodes, input.DisallowConsole)
		if !roleError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
}

func invalidRole(c *gin.Context) {
	writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "角色参数不符合要求")
}

func roleError(c *gin.Context, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, auth.ErrSession):
		unauthorized(c)
	case errors.Is(err, auth.ErrForbidden):
		writeError(c, http.StatusForbidden, "FORBIDDEN", "没有执行该操作的权限")
	case errors.Is(err, system.ErrRoleNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "角色不存在")
	case errors.Is(err, system.ErrRoleCode):
		writeError(c, http.StatusConflict, "DUPLICATE_ROLE_CODE", "角色编码已存在")
	case errors.Is(err, system.ErrRoleVersion):
		writeError(c, http.StatusConflict, "VERSION_CONFLICT", "角色已被更新，请刷新列表后重试")
	case errors.Is(err, system.ErrBuiltInRole):
		writeError(c, http.StatusForbidden, "BUILT_IN_ROLE_PROTECTED", "内置超级管理员角色受保护")
	case errors.Is(err, system.ErrPermissionCode):
		writeError(c, http.StatusBadRequest, "INVALID_PERMISSION", "权限码不存在、不可分配或重复")
	default:
		unavailable(c)
	}
	return true
}
