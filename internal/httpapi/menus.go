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

func RegisterMenus(router *gin.Engine, service *auth.Service, menus system.Menus, origin string) {
	routes := router.Group("/api/v1/menus")
	list := protect(service, func(c *gin.Context, account auth.Account, _ string) {
		rows, err := menus.List(c.Request.Context(), account)
		if !menuError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": rows})
		}
	})
	routes.GET("", list)
	routes.GET("/tree", list)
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
	routes.POST("", protectWrite(service, system.MenuCreate, "MENU", func(c *gin.Context, account auth.Account, _ string) {
		var input struct {
			ParentID       json.RawMessage `json:"parent_id"`
			Kind           string          `json:"kind" binding:"required,oneof=CATALOG PAGE BUTTON"`
			Title          string          `json:"title"`
			Icon           *string         `json:"icon"`
			IconColor      *string         `json:"icon_color"`
			RoutePath      string          `json:"route_path"`
			OpenMode       string          `json:"open_mode"`
			TargetURL      string          `json:"target_url"`
			PermissionCode string          `json:"permission_code"`
			SortOrder      int             `json:"sort_order" binding:"min=0,max=999999"`
			Status         string          `json:"status" binding:"omitempty,oneof=ENABLED DISABLED"`
		}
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
	routes.PATCH("/:id", protectWrite(service, system.MenuUpdate, "MENU", func(c *gin.Context, account auth.Account, _ string) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			invalidMenu(c)
			return
		}
		var input struct {
			Version        int64           `json:"version" binding:"required,min=1"`
			ParentID       json.RawMessage `json:"parent_id"`
			Kind           json.RawMessage `json:"kind"`
			RoutePath      json.RawMessage `json:"route_path"`
			OpenMode       *string         `json:"open_mode"`
			TargetURL      json.RawMessage `json:"target_url"`
			PermissionCode json.RawMessage `json:"permission_code"`
			Title          *string         `json:"title"`
			Icon           json.RawMessage `json:"icon"`
			IconColor      json.RawMessage `json:"icon_color"`
			SortOrder      *int            `json:"sort_order" binding:"omitempty,min=0,max=999999"`
			Status         *string         `json:"status" binding:"omitempty,oneof=ENABLED DISABLED"`
		}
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
