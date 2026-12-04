package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/system"
)

var (
	menuPermission = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._-]{0,127}$`)
	menuRoute      = regexp.MustCompile(`^/[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*$`)
	menuIcon       = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	menuIconColor  = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

type menuCreateRequest struct {
	// Omit this field to keep the parent on update. Use null for a root menu.
	ParentID       json.RawMessage `json:"parent_id" swaggertype:"string" extensions:"x-nullable"`
	Kind           string          `json:"kind" binding:"required,oneof=CATALOG PAGE BUTTON" enums:"CATALOG,PAGE,BUTTON"`
	Title          string          `json:"title"`
	Icon           *string         `json:"icon" extensions:"x-nullable"`
	IconColor      *string         `json:"icon_color" extensions:"x-nullable"`
	RoutePath      string          `json:"route_path"`
	OpenMode       string          `json:"open_mode" enums:"INTERNAL,IFRAME,NEW_WINDOW"`
	TargetURL      string          `json:"target_url"`
	PermissionCode string          `json:"permission_code"`
	SortOrder      int             `json:"sort_order" binding:"min=0,max=999999"`
	Status         string          `json:"status" binding:"omitempty,oneof=ENABLED DISABLED" enums:"ENABLED,DISABLED"`
}

type menuUpdateRequest struct {
	Version int64 `json:"version" binding:"required,min=1"`
	// Omit this field to keep the parent on update. Use null for a root menu.
	ParentID       json.RawMessage `json:"parent_id" swaggertype:"string" extensions:"x-nullable"`
	Kind           json.RawMessage `json:"kind" swaggerignore:"true"`
	RoutePath      json.RawMessage `json:"route_path" swaggertype:"string"`
	OpenMode       *string         `json:"open_mode" enums:"INTERNAL,IFRAME,NEW_WINDOW"`
	TargetURL      json.RawMessage `json:"target_url" swaggertype:"string"`
	PermissionCode json.RawMessage `json:"permission_code" swaggerignore:"true"`
	Title          *string         `json:"title"`
	Icon           json.RawMessage `json:"icon" swaggertype:"string" extensions:"x-nullable"`
	IconColor      json.RawMessage `json:"icon_color" swaggertype:"string" extensions:"x-nullable"`
	SortOrder      *int            `json:"sort_order" binding:"omitempty,min=0,max=999999"`
	Status         *string         `json:"status" binding:"omitempty,oneof=ENABLED DISABLED" enums:"ENABLED,DISABLED"`
}

func RegisterMenus(router *gin.Engine, service *auth.Service, menus system.Menus, origin string) {
	routes := router.Group("/api/v1/menus")
	list := protect(service, func(c *gin.Context, account auth.Account, _ string) {
		rows, err := menus.List(c.Request.Context(), account)
		if !menuError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": rows})
		}
	})
	// @Summary 查询菜单列表
	// @Tags 菜单管理
	// @Description 所需权限：system:menu:list
	// @Security BearerAuth
	// @Produce json
	// @Success 200 {object} swaggerData{data=[]system.Menu} "操作成功"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/menus [get]
	routes.GET("", list)
	// @Summary 查询菜单层级节点
	// @Tags 菜单管理
	// @Description 节点使用 parent_id 表示上下级关系。
	// @Description 所需权限：system:menu:list
	// @Security BearerAuth
	// @Produce json
	// @Success 200 {object} swaggerData{data=[]system.Menu} "操作成功"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/menus/tree [get]
	routes.GET("/tree", list)
	// @Summary 获取菜单详情
	// @Tags 菜单管理
	// @Description 所需权限：system:menu:read
	// @Security BearerAuth
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Success 200 {object} swaggerData{data=system.Menu} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/menus/{id} [get]
	routes.GET("/:id", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidMenu(c)
			return
		}
		row, err := menus.Get(c.Request.Context(), account, id)
		if !menuError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
	// @Summary 新增菜单
	// @Tags 菜单管理
	// @Description 所需权限：system:menu:create
	// @Description 仅超级管理员可修改菜单。
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param body body menuCreateRequest true "请求数据"
	// @Success 201 {object} swaggerData{data=system.Menu} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/menus [post]
	routes.POST("", protectWrite(service, system.MenuCreate, "MENU", func(c *gin.Context, account auth.Account, _ string) {
		var input menuCreateRequest
		if !bindJSON(c, origin, &input) {
			return
		}
		input.Title = strings.TrimSpace(input.Title)
		input.PermissionCode = strings.TrimSpace(input.PermissionCode)
		parent, ok := parseMenuParent(input.ParentID)
		if input.OpenMode == "" {
			input.OpenMode = "INTERNAL"
		}
		destination, validDestination := parseMenuDestination(input.Kind, input.OpenMode, input.RoutePath, input.TargetURL)
		if !ok || !validMenuTitle(input.Title) ||
			(input.Icon != nil && (input.Kind == "BUTTON" || !menuIcon.MatchString(*input.Icon))) ||
			(input.IconColor != nil && (input.Icon == nil || !menuIconColor.MatchString(*input.IconColor))) ||
			(input.PermissionCode != "" && !menuPermission.MatchString(input.PermissionCode)) ||
			(input.Kind == "BUTTON" && input.PermissionCode == "") ||
			!validDestination {
			invalidMenu(c)
			return
		}
		if input.Status == "" {
			input.Status = "ENABLED"
		}
		node := auth.Menu{ParentID: parent, Kind: input.Kind, Title: input.Title, Icon: input.Icon, IconColor: input.IconColor,
			RoutePath: destination.RoutePath, OpenMode: destination.OpenMode, TargetURL: destination.TargetURL}
		if input.PermissionCode != "" {
			node.PermissionCode = &input.PermissionCode
		}
		row, err := menus.Create(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"),
			system.Menu{Menu: node, SortOrder: input.SortOrder, Status: input.Status})
		if !menuError(c, err) {
			c.JSON(http.StatusCreated, gin.H{"data": row})
		}
	}))
	// @Summary 更新菜单
	// @Tags 菜单管理
	// @Description 所需权限：system:menu:update
	// @Description 仅超级管理员可修改菜单。类型和权限标识不可编辑，自定义页面可更改打开方式。
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Param body body menuUpdateRequest true "请求数据"
	// @Success 200 {object} swaggerData{data=system.Menu} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/menus/{id} [patch]
	routes.PATCH("/:id", protectWrite(service, system.MenuUpdate, "MENU", func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidMenu(c)
			return
		}
		var input menuUpdateRequest
		if !bindJSON(c, origin, &input) {
			return
		}
		if len(input.Kind) != 0 || len(input.PermissionCode) != 0 {
			writeError(c, http.StatusBadRequest, "MENU_FIELDS_IMMUTABLE", "节点类型和权限标识创建后固定")
			return
		}
		var destination *system.MenuDestination
		if input.OpenMode != nil {
			var path, target string
			if len(input.RoutePath) != 0 && json.Unmarshal(input.RoutePath, &path) != nil ||
				len(input.TargetURL) != 0 && json.Unmarshal(input.TargetURL, &target) != nil {
				invalidMenu(c)
				return
			}
			value, ok := parseMenuDestination("PAGE", *input.OpenMode, path, target)
			if !ok {
				invalidMenu(c)
				return
			}
			destination = &value
		} else if len(input.RoutePath) != 0 || len(input.TargetURL) != 0 {
			invalidMenu(c)
			return
		}
		parent, ok := parseMenuParent(input.ParentID)
		move := len(input.ParentID) != 0
		changeIcon := len(input.Icon) != 0
		changeIconColor := len(input.IconColor) != 0
		var icon *string
		var color *string
		if changeIcon && (json.Unmarshal(input.Icon, &icon) != nil || (icon != nil && !menuIcon.MatchString(*icon))) {
			invalidMenu(c)
			return
		}
		if changeIconColor && (json.Unmarshal(input.IconColor, &color) != nil || (color != nil && !menuIconColor.MatchString(*color))) {
			invalidMenu(c)
			return
		}
		if !ok || (!move && !changeIcon && !changeIconColor && input.Title == nil && input.SortOrder == nil && input.Status == nil && destination == nil) {
			invalidMenu(c)
			return
		}
		if input.Title != nil {
			*input.Title = strings.TrimSpace(*input.Title)
			if !validMenuTitle(*input.Title) {
				invalidMenu(c)
				return
			}
		}
		row, err := menus.Update(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), id,
			system.MenuPatch{Version: input.Version, Move: move, ParentID: parent, Title: input.Title, ChangeIcon: changeIcon, Icon: icon,
				ChangeIconColor: changeIconColor, IconColor: color,
				SortOrder: input.SortOrder, Status: input.Status, Destination: destination})
		if !menuError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
	// @Summary 删除菜单
	// @Tags 菜单管理
	// @Description 所需权限：system:menu:delete
	// @Description 仅超级管理员可删除菜单。删除会清理后代与角色关联，含内置节点的分支受保护。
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
	// @Router /api/v1/menus/{id} [delete]
	routes.DELETE("/:id", protectWrite(service, system.MenuDelete, "MENU", func(c *gin.Context, account auth.Account, _ string) {
		id, idErr := strconv.ParseInt(c.Param("id"), 10, 64)
		version, versionErr := strconv.ParseInt(c.Query("version"), 10, 64)
		if idErr != nil || versionErr != nil || id < 1 || version < 1 {
			invalidMenu(c)
			return
		}
		if !menuError(c, menus.Delete(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), id, version)) {
			c.Status(http.StatusNoContent)
		}
	}))
}

func parseMenuDestination(kind, mode, path, target string) (system.MenuDestination, bool) {
	destination := system.MenuDestination{OpenMode: mode}
	path, target = strings.TrimSpace(path), strings.TrimSpace(target)
	if kind != "PAGE" {
		return destination, mode == "INTERNAL" && path == "" && target == ""
	}
	switch mode {
	case "INTERNAL":
		if strings.HasPrefix(path, "#") {
			path = "/" + strings.TrimPrefix(path, "#")
		}
		destination.RoutePath = &path
		return destination, target == "" && len(path) <= 128 && menuRoute.MatchString(path)
	case "IFRAME", "NEW_WINDOW":
		if path != "" || len(target) > 2048 || strings.ContainsAny(target, "\\ \t\r\n") {
			return destination, false
		}
		parsed, err := url.Parse(target)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Hostname() == "" || parsed.User != nil {
			return destination, false
		}
		destination.TargetURL = &target
		return destination, true
	}
	return destination, false
}

func parseMenuParent(raw json.RawMessage) (*int64, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, true
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, false
	}
	id, err := strconv.ParseInt(value, 10, 64)
	return &id, err == nil && id > 0
}

func validMenuTitle(title string) bool {
	return title != "" && utf8.RuneCountInString(title) <= 100 && !strings.ContainsRune(title, 0)
}

func invalidMenu(c *gin.Context) {
	writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "菜单参数不符合要求")
}

func menuError(c *gin.Context, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, auth.ErrSession):
		unauthorized(c)
	case errors.Is(err, auth.ErrForbidden):
		writeError(c, http.StatusForbidden, "FORBIDDEN", "没有执行该操作的权限")
	case errors.Is(err, system.ErrMenuNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "菜单不存在")
	case errors.Is(err, system.ErrMenuParent):
		writeError(c, http.StatusBadRequest, "INVALID_MENU_PARENT", "请选择有效的上级菜单，且不能形成循环")
	case errors.Is(err, system.ErrMenuVersion):
		writeError(c, http.StatusConflict, "VERSION_CONFLICT", "菜单已被更新，请刷新列表后重试")
	case errors.Is(err, system.ErrMenuCode):
		writeError(c, http.StatusConflict, "DUPLICATE_PERMISSION_CODE", "权限标识已存在")
	case errors.Is(err, system.ErrBuiltInMenu):
		writeError(c, http.StatusForbidden, "BUILT_IN_MENU_PROTECTED", "该菜单或下级菜单包含内置节点，无法删除")
	case errors.Is(err, system.ErrMenuDestination):
		writeError(c, http.StatusBadRequest, "MENU_FIELDS_IMMUTABLE", "仅自定义页面可修改打开方式和目标地址")
	case errors.Is(err, system.ErrMenuIcon):
		writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "仅目录和页面支持菜单图标")
	case errors.Is(err, system.ErrMenuIconColor):
		writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "请先选择图标再设置颜色")
	default:
		unavailable(c)
	}
	return true
}
