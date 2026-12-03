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

func RegisterRoles(router *gin.Engine, service *auth.Service, roles system.Roles, origin string) {
	routes := router.Group("/api/v1/roles")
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
	routes.POST("", protectWrite(service, system.RoleCreate, "ROLE", func(c *gin.Context, account auth.Account, _ string) {
		var input struct {
			Code   string `json:"code" binding:"required,max=64"`
			Name   string `json:"name" binding:"required,max=100"`
			Status string `json:"status" binding:"omitempty,oneof=ENABLED DISABLED"`
		}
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
			system.Role{Code: input.Code, Name: input.Name, Status: input.Status})
		if !roleError(c, err) {
			c.JSON(http.StatusCreated, gin.H{"data": row})
		}
	}))
	routes.PATCH("/:id", protectWrite(service, system.RoleUpdate, "ROLE", func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidRole(c)
			return
		}
		var input struct {
			Version int64           `json:"version" binding:"required,min=1"`
			Code    json.RawMessage `json:"code"`
			Name    json.RawMessage `json:"name"`
			Status  json.RawMessage `json:"status"`
		}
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
	routes.GET("/:id/menus", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidRole(c)
			return
		}
		selection, err := roles.MenuSelection(c.Request.Context(), account, id)
		if !roleError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": selection})
		}
	}))
	routes.PUT("/:id/menus", protectWrite(service, system.RoleGrant, "ROLE", func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidRole(c)
			return
		}
		var input struct {
			Version int64    `json:"version" binding:"required,min=1"`
			MenuIDs []string `json:"menu_ids" binding:"required"`
		}
		if !bindJSON(c, origin, &input) {
			return
		}
		menuIDs, ok := parseDistinctIDs(input.MenuIDs)
		if !ok {
			invalidRole(c)
			return
		}
		row, err := roles.ReplaceMenus(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), id, input.Version, menuIDs)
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
	case errors.Is(err, system.ErrMenuNotFound):
		writeError(c, http.StatusNotFound, "MENU_NOT_FOUND", "所选菜单已不存在，请刷新后重试")
	case errors.Is(err, system.ErrDisabledMenu):
		writeError(c, http.StatusConflict, "MENU_DISABLED", "所选菜单或上级菜单已停用，请刷新后重试")
	default:
		unavailable(c)
	}
	return true
}
