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

type userCreateRequest struct {
	Invite      string `json:"invite_email" binding:"omitempty,max=254"`
	Username    string `json:"username" binding:"required,max=64"`
	DisplayName string `json:"display_name" binding:"required,max=100"`
	Status      string `json:"status" binding:"omitempty,oneof=ENABLED DISABLED" enums:"ENABLED,DISABLED"`
}

type userUpdateRequest struct {
	Version     int64           `json:"version" binding:"required,min=1"`
	Username    json.RawMessage `json:"username" swaggerignore:"true"`
	DisplayName json.RawMessage `json:"display_name" swaggertype:"string"`
	Status      json.RawMessage `json:"status" swaggertype:"string" enums:"ENABLED,DISABLED"`
}

type userRoleAssignmentRequest struct {
	Version int64 `json:"version" binding:"required,min=1"`
	// An empty array removes all assignments.
	RoleIDs []string `json:"role_ids" binding:"required"`
}

type userPasswordResetRequest struct {
	Version int64 `json:"version" binding:"required,min=1"`
	// Required only when resetting a super administrator.
	Password string `json:"new_password" binding:"omitempty,min=10,max=128"`
}

func RegisterUsers(router *gin.Engine, service *auth.Service, users system.Users, origin string) {
	routes := router.Group("/api/v1/users")
	// @Summary 查询用户列表
	// @Tags 用户管理
	// @Description 所需权限：system:user:list
	// @Security BearerAuth
	// @Produce json
	// @Param page query integer false "页码" default(1) minimum(1) maximum(1000000)
	// @Param page_size query integer false "每页记录数" default(20) minimum(1) maximum(100)
	// @Param username query string false "账号搜索"
	// @Param status query string false "状态" Enums(ENABLED,DISABLED)
	// @Success 200 {object} swaggerPage{data=[]system.User} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/users [get]
	routes.GET("", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		page, pageErr := strconv.Atoi(c.DefaultQuery("page", "1"))
		size, sizeErr := strconv.Atoi(c.DefaultQuery("page_size", "20"))
		username := strings.TrimSpace(c.Query("username"))
		status := c.Query("status")
		if pageErr != nil || sizeErr != nil || page < 1 || page > 1_000_000 || size < 1 || size > 100 ||
			!utf8.ValidString(username) || utf8.RuneCountInString(username) > 64 || strings.ContainsRune(username, 0) ||
			(status != "" && status != "ENABLED" && status != "DISABLED") {
			invalidUser(c)
			return
		}
		rows, total, err := users.List(c.Request.Context(), account, system.UserListQuery{
			Page: page, Size: size, Username: username, Status: status,
		})
		if !userError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": rows, "total": total, "page": page, "page_size": size})
		}
	}))
	// @Summary 获取用户详情
	// @Tags 用户管理
	// @Description 所需权限：system:user:read
	// @Security BearerAuth
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Success 200 {object} swaggerData{data=system.User} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/users/{id} [get]
	routes.GET("/:id", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidUser(c)
			return
		}
		row, err := users.Get(c.Request.Context(), account, id)
		if !userError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
	// @Summary 新增用户
	// @Tags 用户管理
	// @Description 所需权限：system:user:create。返回一次性激活码，账号激活前不能登录。
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param body body userCreateRequest true "请求数据"
	// @Success 201 {object} swaggerData{data=system.CreatedUser} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/users [post]
	routes.POST("", protectWrite(service, system.UserCreate, "USER", func(c *gin.Context, account auth.Account, _ string) {
		var input userCreateRequest
		if !bindJSON(c, origin, &input) {
			return
		}
		username, name := strings.TrimSpace(input.Username), strings.TrimSpace(input.DisplayName)
		if username == "" || name == "" ||
			strings.ContainsRune(username, 0) || strings.ContainsRune(name, 0) {
			invalidUser(c)
			return
		}
		if input.Status == "" {
			input.Status = "ENABLED"
		}
		row, err := users.Create(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"),
			system.User{Username: username, DisplayName: name, Status: input.Status}, input.Invite)
		if !userError(c, err) {
			c.Header("Cache-Control", "no-store")
			c.JSON(http.StatusCreated, gin.H{"data": row})
		}
	}))
	// @Summary 更新用户
	// @Tags 用户管理
	// @Description 所需权限：system:user:update
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Param body body userUpdateRequest true "请求数据"
	// @Success 200 {object} swaggerData{data=system.User} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/users/{id} [patch]
	routes.PATCH("/:id", protectWrite(service, system.UserUpdate, "USER", func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidUser(c)
			return
		}
		var input userUpdateRequest
		if !bindJSON(c, origin, &input) {
			return
		}
		if len(input.Username) != 0 {
			writeError(c, http.StatusBadRequest, "USERNAME_IMMUTABLE", "账号创建后不能修改")
			return
		}
		patch := system.UserPatch{Version: input.Version}
		if len(input.DisplayName) != 0 {
			var name string
			if json.Unmarshal(input.DisplayName, &name) != nil || !utf8.ValidString(name) ||
				utf8.RuneCountInString(name) > 100 || strings.ContainsRune(name, 0) {
				invalidUser(c)
				return
			}
			name = strings.TrimSpace(name)
			if name == "" {
				invalidUser(c)
				return
			}
			patch.DisplayName = &name
		}
		if len(input.Status) != 0 {
			var status string
			if json.Unmarshal(input.Status, &status) != nil || (status != "ENABLED" && status != "DISABLED") {
				invalidUser(c)
				return
			}
			patch.Status = &status
		}
		if patch.DisplayName == nil && patch.Status == nil {
			invalidUser(c)
			return
		}
		row, err := users.Update(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), id, patch)
		if !userError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
	// @Summary 删除用户
	// @Tags 用户管理
	// @Description 所需权限：system:user:delete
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
	// @Router /api/v1/users/{id} [delete]
	routes.DELETE("/:id", protectWrite(service, system.UserDelete, "USER", func(c *gin.Context, account auth.Account, _ string) {
		id, idErr := strconv.ParseInt(c.Param("id"), 10, 64)
		version, versionErr := strconv.ParseInt(c.Query("version"), 10, 64)
		if idErr != nil || versionErr != nil || id < 1 || version < 1 {
			invalidUser(c)
			return
		}
		if !userError(c, users.Delete(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), id, version)) {
			c.Status(http.StatusNoContent)
		}
	}))
	// @Summary 查询用户角色分配
	// @Tags 用户管理
	// @Description 所需权限：system:user:grant
	// @Security BearerAuth
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Success 200 {object} swaggerData{data=system.UserRoleSelection} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/users/{id}/roles [get]
	routes.GET("/:id/roles", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidUser(c)
			return
		}
		selection, err := users.RoleSelection(c.Request.Context(), account, id)
		if !userError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": selection})
		}
	}))
	// @Summary 替换用户角色
	// @Tags 用户管理
	// @Description 所需权限：system:user:grant
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Param body body userRoleAssignmentRequest true "请求数据"
	// @Success 200 {object} swaggerData{data=system.User} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/users/{id}/roles [put]
	routes.PUT("/:id/roles", protectWrite(service, system.UserGrant, "USER", func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidUser(c)
			return
		}
		var input userRoleAssignmentRequest
		if !bindJSONLimit(c, origin, &input, maxAssignmentBody) {
			return
		}
		roleIDs, ok := parseAssignmentIDs(c, input.RoleIDs, invalidUser)
		if !ok {
			return
		}
		row, err := users.ReplaceRoles(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), id, input.Version, roleIDs)
		if !userError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
	// @Summary 重置用户密码
	// @Tags 用户管理
	// @Description 所需权限：system:user:reset-password。普通用户返回新激活码，超管须提供专用密码。
	// @Security BearerAuth
	// @Accept json
	// @Param id path string true "资源 ID"
	// @Param body body userPasswordResetRequest true "请求数据"
	// @Success 200 {object} swaggerData{data=system.UserActivation} "普通用户的激活码"
	// @Success 204 "超级管理员密码已重置"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/users/{id}/reset-password [post]
	routes.POST("/:id/reset-password", protectWrite(service, system.UserResetPassword, "USER", func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidUser(c)
			return
		}
		var input userPasswordResetRequest
		if !bindJSON(c, origin, &input) {
			return
		}
		activation, err := users.ResetPassword(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), id, input.Version, input.Password)
		if userError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		if activation == nil {
			c.Status(http.StatusNoContent)
		} else {
			c.JSON(http.StatusOK, gin.H{"data": activation})
		}
	}))
}

func invalidUser(c *gin.Context) {
	writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "用户参数不符合要求")
}

func userError(c *gin.Context, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, auth.ErrSession):
		unauthorized(c)
	case errors.Is(err, auth.ErrForbidden):
		writeError(c, http.StatusForbidden, "FORBIDDEN", "没有执行该操作的权限")
	case errors.Is(err, system.ErrUserNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "用户不存在")
	case errors.Is(err, system.ErrRoleNotFound):
		writeError(c, http.StatusNotFound, "ROLE_NOT_FOUND", "所选角色已不存在，请重新打开分配窗口")
	case errors.Is(err, system.ErrDisabledRole):
		writeError(c, http.StatusConflict, "ROLE_DISABLED", "所选角色已停用，请重新打开分配窗口")
	case emailError(c, err):
		return true
	case errors.Is(err, system.ErrDuplicateUsername):
		writeError(c, http.StatusConflict, "DUPLICATE_USERNAME", "账号已存在")
	case errors.Is(err, system.ErrUserVersion):
		writeError(c, http.StatusConflict, "VERSION_CONFLICT", "用户已被更新，请刷新列表后重试")
	case errors.Is(err, system.ErrInitialPasswordUnset):
		writeError(c, http.StatusConflict, "INITIAL_PASSWORD_UNSET", "请联系超级管理员在参数管理中设置 sys.init.password")
	case errors.Is(err, system.ErrPersonalAdminPassword):
		writeError(c, http.StatusBadRequest, "ADMIN_PASSWORD_REQUIRED", "请为超级管理员输入专用密码")
	case errors.Is(err, system.ErrAdminRoleAssignment):
		writeError(c, http.StatusForbidden, "ADMIN_ROLE_RESERVED", "超级管理员由系统初始化创建，不能分配该角色")
	case errors.Is(err, system.ErrLastAdmin):
		writeError(c, http.StatusConflict, "LAST_ADMIN_REQUIRED", "至少保留一名启用的超级管理员")
	case errors.Is(err, system.ErrAdminDelete):
		writeError(c, http.StatusForbidden, "ADMIN_DELETE_FORBIDDEN", "超级管理员账号不能删除")
	case errors.Is(err, system.ErrAdminRoles):
		writeError(c, http.StatusForbidden, "ADMIN_ROLES_PROTECTED", "超级管理员默认拥有全部权限，角色固定")
	default:
		unavailable(c)
	}
	return true
}
