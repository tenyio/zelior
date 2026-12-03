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

func RegisterUsers(router *gin.Engine, service *auth.Service, users system.Users, origin string) {
	routes := router.Group("/api/v1/users")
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
	routes.POST("", protectWrite(service, system.UserCreate, "USER", func(c *gin.Context, account auth.Account, _ string) {
		var input struct {
			Username    string `json:"username" binding:"required,max=64"`
			DisplayName string `json:"display_name" binding:"required,max=100"`
			Password    string `json:"password" binding:"required,min=10,max=128"`
			Status      string `json:"status" binding:"omitempty,oneof=ENABLED DISABLED"`
		}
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
			system.User{Username: username, DisplayName: name, Status: input.Status}, input.Password)
		if !userError(c, err) {
			c.JSON(http.StatusCreated, gin.H{"data": row})
		}
	}))
	routes.PATCH("/:id", protectWrite(service, system.UserUpdate, "USER", func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidUser(c)
			return
		}
		var input struct {
			Version     int64           `json:"version" binding:"required,min=1"`
			Username    json.RawMessage `json:"username"`
			DisplayName json.RawMessage `json:"display_name"`
			Status      json.RawMessage `json:"status"`
		}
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
	routes.PUT("/:id/roles", protectWrite(service, system.UserGrant, "USER", func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidUser(c)
			return
		}
		var input struct {
			Version int64    `json:"version" binding:"required,min=1"`
			RoleIDs []string `json:"role_ids" binding:"required"`
		}
		if !bindJSON(c, origin, &input) {
			return
		}
		roleIDs, ok := parseDistinctIDs(input.RoleIDs)
		if !ok {
			invalidUser(c)
			return
		}
		row, err := users.ReplaceRoles(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), id, input.Version, roleIDs)
		if !userError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
	routes.POST("/:id/reset-password", protectWrite(service, system.UserResetPassword, "USER", func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidUser(c)
			return
		}
		var input struct {
			Version  int64  `json:"version" binding:"required,min=1"`
			Password string `json:"new_password" binding:"required,min=10,max=128"`
		}
		if !bindJSON(c, origin, &input) {
			return
		}
		if !userError(c, users.ResetPassword(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), id, input.Version, input.Password)) {
			c.Status(http.StatusNoContent)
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
	case errors.Is(err, system.ErrDuplicateUsername):
		writeError(c, http.StatusConflict, "DUPLICATE_USERNAME", "账号已存在")
	case errors.Is(err, system.ErrUserVersion):
		writeError(c, http.StatusConflict, "VERSION_CONFLICT", "用户已被更新，请刷新列表后重试")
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
