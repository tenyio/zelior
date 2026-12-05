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

// The shared patch binder rejects item fields on a type and type fields on an item.
type swaggerDictionaryTypePatch struct {
	Version int64  `json:"version" binding:"required" minimum:"1"`
	Name    string `json:"name" maxlength:"100"`
	Status  string `json:"status" enums:"ENABLED,DISABLED"`
}

type swaggerDictionaryItemPatch struct {
	Version   int64  `json:"version" binding:"required" minimum:"1"`
	Label     string `json:"label" maxlength:"100"`
	Status    string `json:"status" enums:"ENABLED,DISABLED"`
	SortOrder int    `json:"sort_order" minimum:"0" maximum:"999999"`
}

type dictionaryTypeCreateRequest struct {
	Code   string `json:"code" validate:"required"`
	Name   string `json:"name" validate:"required"`
	Status string `json:"status" binding:"omitempty,oneof=ENABLED DISABLED" enums:"ENABLED,DISABLED"`
}

type dictionaryItemCreateRequest struct {
	Value     string `json:"value" validate:"required"`
	Label     string `json:"label" validate:"required"`
	SortOrder int    `json:"sort_order" binding:"min=0,max=999999"`
	Status    string `json:"status" binding:"omitempty,oneof=ENABLED DISABLED" enums:"ENABLED,DISABLED"`
}

type dictionaryItemsPage struct {
	Dictionary system.DictionaryType   `json:"dictionary"`
	Data       []system.DictionaryItem `json:"data"`
	Total      int64                   `json:"total"`
	Page       int                     `json:"page"`
	PageSize   int                     `json:"page_size"`
}

type dictionaryBatchDeleteItem struct {
	ID      string `json:"id" binding:"required"`
	Version int64  `json:"version" binding:"required,min=1"`
}

type dictionaryBatchDeleteRequest struct {
	Items []dictionaryBatchDeleteItem `json:"items" binding:"required,min=1,max=100,dive"`
}

func RegisterDictionaries(router *gin.Engine, service *auth.Service, store system.Dictionaries, origin string) {
	// @Summary 查询启用字典选项
	// @Tags 字典管理
	// @Security BearerAuth
	// @Produce json
	// @Param code path string true "字典编码"
	// @Success 200 {object} swaggerData{data=[]system.DictionaryOption} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/dicts/{code} [get]
	router.GET("/api/v1/dicts/:code", protect(service, func(c *gin.Context, _ auth.Account, _ string) {
		rows, err := store.Options(c.Request.Context(), c.Param("code"))
		if dictionaryError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": rows})
		}
	}))

	types := router.Group("/api/v1/dict-types")
	// @Summary 查询字典列表
	// @Tags 字典管理
	// @Description 所需权限：system:dict:list
	// @Security BearerAuth
	// @Produce json
	// @Param page query integer false "页码" default(1) minimum(1) maximum(1000000)
	// @Param page_size query integer false "每页记录数" default(20) minimum(1) maximum(100)
	// @Param keyword query string false "搜索关键词"
	// @Param status query string false "状态" Enums(ENABLED,DISABLED)
	// @Success 200 {object} swaggerPage{data=[]system.DictionaryType} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/dict-types [get]
	types.GET("", protect(service, func(c *gin.Context, actor auth.Account, _ string) {
		query, ok := dictionaryFilters(c)
		if !ok {
			return
		}
		rows, total, err := store.Types(c.Request.Context(), actor, query)
		if dictionaryError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": rows, "total": total, "page": query.Page, "page_size": query.Size})
		}
	}))
	// @Summary 获取字典详情
	// @Tags 字典管理
	// @Description 所需权限：system:dict:read
	// @Security BearerAuth
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Success 200 {object} swaggerData{data=system.DictionaryType} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/dict-types/{id} [get]
	types.GET("/:id", protect(service, func(c *gin.Context, actor auth.Account, _ string) {
		id, ok := dictionaryID(c, "id")
		if !ok {
			return
		}
		row, err := store.Type(c.Request.Context(), actor, id)
		if dictionaryError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
	// @Summary 新增字典
	// @Tags 字典管理
	// @Description 所需权限：system:dict:create
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param body body dictionaryTypeCreateRequest true "请求数据"
	// @Success 201 {object} swaggerData{data=system.DictionaryType} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/dict-types [post]
	types.POST("", protectWrite(service, system.DictionaryCreate, "DICT_TYPE", func(c *gin.Context, actor auth.Account, _ string) {
		var input dictionaryTypeCreateRequest
		if !bindJSON(c, origin, &input) {
			return
		}
		input.Code, input.Name = strings.TrimSpace(input.Code), strings.TrimSpace(input.Name)
		if !system.ValidDictionaryCode(input.Code) || !dictionaryText(input.Name) {
			invalidDictionary(c)
			return
		}
		row, err := store.CreateType(c.Request.Context(), actor, c.Writer.Header().Get("X-Request-ID"), system.DictionaryType{
			Code: input.Code, Name: input.Name, Status: dictionaryStatus(input.Status),
		})
		if dictionaryError(c, err) {
			c.JSON(http.StatusCreated, gin.H{"data": row})
		}
	}))
	// @Summary 更新字典
	// @Tags 字典管理
	// @Description 所需权限：system:dict:update
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Param body body swaggerDictionaryTypePatch true "请求数据"
	// @Success 200 {object} swaggerData{data=system.DictionaryType} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/dict-types/{id} [patch]
	types.PATCH("/:id", protectWrite(service, system.DictionaryUpdate, "DICT_TYPE", func(c *gin.Context, actor auth.Account, _ string) {
		id, ok := dictionaryID(c, "id")
		if !ok {
			return
		}
		patch, ok := bindDictionaryPatch(c, origin, false)
		if !ok {
			return
		}
		row, err := store.UpdateType(c.Request.Context(), actor, c.Writer.Header().Get("X-Request-ID"), id, patch)
		if dictionaryError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
	// @Summary 删除字典
	// @Tags 字典管理
	// @Description 所需权限：system:dict:delete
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
	// @Router /api/v1/dict-types/{id} [delete]
	types.DELETE("/:id", protectWrite(service, system.DictionaryDelete, "DICT_TYPE", func(c *gin.Context, actor auth.Account, _ string) {
		id, ok := dictionaryID(c, "id")
		if !ok {
			return
		}
		version, ok := dictionaryVersion(c)
		if ok && dictionaryError(c, store.DeleteType(c.Request.Context(), actor, c.Writer.Header().Get("X-Request-ID"), id, version)) {
			c.Status(http.StatusNoContent)
		}
	}))

	items := types.Group("/:id/items")
	// @Summary 查询字典明细
	// @Tags 字典管理
	// @Description 所需权限：system:dict:list
	// @Security BearerAuth
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Param page query integer false "页码" default(1) minimum(1) maximum(1000000)
	// @Param page_size query integer false "每页记录数" default(20) minimum(1) maximum(100)
	// @Param keyword query string false "搜索关键词"
	// @Param status query string false "状态" Enums(ENABLED,DISABLED)
	// @Param view query string false "tree 返回完整明细供层级视图使用，此模式由客户端筛选和分页" Enums(tree)
	// @Success 200 {object} dictionaryItemsPage "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "字典不存在"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/dict-types/{id}/items [get]
	items.GET("", protect(service, func(c *gin.Context, actor auth.Account, _ string) {
		parent, ok := dictionaryID(c, "id")
		if !ok {
			return
		}
		query, ok := dictionaryFilters(c)
		if !ok {
			return
		}
		switch c.Query("view") {
		case "":
		case "tree":
			query.Hierarchy = true
		default:
			invalidDictionary(c)
			return
		}
		page, err := store.Items(c.Request.Context(), actor, parent, query)
		if dictionaryError(c, err) {
			if query.Hierarchy {
				query.Page, query.Size = 1, max(1, len(page.Rows))
			}
			c.JSON(http.StatusOK, dictionaryItemsPage{
				Dictionary: page.Dictionary, Data: page.Rows, Total: page.Total, Page: query.Page, PageSize: query.Size,
			})
		}
	}))
	// @Summary 获取字典明细详情
	// @Tags 字典管理
	// @Description 所需权限：system:dict:read
	// @Security BearerAuth
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Param itemID path string true "明细 ID"
	// @Success 200 {object} swaggerData{data=system.DictionaryItem} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/dict-types/{id}/items/{itemID} [get]
	items.GET("/:itemID", protect(service, func(c *gin.Context, actor auth.Account, _ string) {
		parent, id, ok := dictionaryItemIDs(c)
		if !ok {
			return
		}
		row, err := store.Item(c.Request.Context(), actor, parent, id)
		if dictionaryError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
	// @Summary 新增字典明细
	// @Tags 字典管理
	// @Description 所需权限：system:dict:create
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Param body body dictionaryItemCreateRequest true "请求数据"
	// @Success 201 {object} swaggerData{data=system.DictionaryItem} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/dict-types/{id}/items [post]
	items.POST("", protectWrite(service, system.DictionaryCreate, "DICT_ITEM", func(c *gin.Context, actor auth.Account, _ string) {
		parent, ok := dictionaryID(c, "id")
		if !ok {
			return
		}
		var input dictionaryItemCreateRequest
		if !bindJSON(c, origin, &input) {
			return
		}
		input.Value, input.Label = strings.TrimSpace(input.Value), strings.TrimSpace(input.Label)
		if !dictionaryText(input.Label) || !dictionaryText(input.Value) {
			invalidDictionary(c)
			return
		}
		row, err := store.CreateItem(c.Request.Context(), actor, c.Writer.Header().Get("X-Request-ID"), system.DictionaryItem{
			TypeID: parent, Value: input.Value, Label: input.Label, SortOrder: input.SortOrder, Status: dictionaryStatus(input.Status),
		})
		if dictionaryError(c, err) {
			c.JSON(http.StatusCreated, gin.H{"data": row})
		}
	}))
	// @Summary 更新字典明细
	// @Tags 字典管理
	// @Description 所需权限：system:dict:update
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param id path string true "资源 ID"
	// @Param itemID path string true "明细 ID"
	// @Param body body swaggerDictionaryItemPatch true "请求数据"
	// @Success 200 {object} swaggerData{data=system.DictionaryItem} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/dict-types/{id}/items/{itemID} [patch]
	items.PATCH("/:itemID", protectWrite(service, system.DictionaryUpdate, "DICT_ITEM", func(c *gin.Context, actor auth.Account, _ string) {
		parent, id, ok := dictionaryItemIDs(c)
		if !ok {
			return
		}
		patch, ok := bindDictionaryPatch(c, origin, true)
		if !ok {
			return
		}
		row, err := store.UpdateItem(c.Request.Context(), actor, c.Writer.Header().Get("X-Request-ID"), parent, id, patch)
		if dictionaryError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
	// @Summary 删除字典明细
	// @Tags 字典管理
	// @Description 所需权限：system:dict:delete
	// @Security BearerAuth
	// @Param id path string true "资源 ID"
	// @Param itemID path string true "明细 ID"
	// @Param version query integer true "当前记录版本" minimum(1)
	// @Success 204 "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "资源不存在"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/dict-types/{id}/items/{itemID} [delete]
	items.DELETE("/:itemID", protectWrite(service, system.DictionaryDelete, "DICT_ITEM", func(c *gin.Context, actor auth.Account, _ string) {
		parent, id, ok := dictionaryItemIDs(c)
		if !ok {
			return
		}
		version, ok := dictionaryVersion(c)
		if ok && dictionaryError(c, store.DeleteItem(c.Request.Context(), actor, c.Writer.Header().Get("X-Request-ID"), parent, id, version)) {
			c.Status(http.StatusNoContent)
		}
	}))
	// @Summary 批量删除同一字典的明细
	// @Tags 字典管理
	// @Description 所需权限：system:dict:delete。全部明细存在且版本匹配时才删除。
	// @Security BearerAuth
	// @Accept json
	// @Param id path string true "字典 ID"
	// @Param body body dictionaryBatchDeleteRequest true "待删除明细和当前版本"
	// @Success 204 "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 404 {object} apiErrorResponse "字典或明细不存在"
	// @Failure 409 {object} apiErrorResponse "版本冲突，整批保留"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/dict-types/{id}/items/batch-delete [post]
	items.POST("/batch-delete", protectWrite(service, system.DictionaryDelete, "DICT_TYPE", func(c *gin.Context, actor auth.Account, _ string) {
		parent, ok := dictionaryID(c, "id")
		var input dictionaryBatchDeleteRequest
		if !ok || !bindJSON(c, origin, &input) {
			return
		}
		versions := make(map[int64]int64, len(input.Items))
		for _, item := range input.Items {
			id, err := strconv.ParseInt(item.ID, 10, 64)
			if err != nil || id < 1 || versions[id] != 0 {
				invalidDictionary(c)
				return
			}
			versions[id] = item.Version
		}
		if dictionaryError(c, store.DeleteItems(c.Request.Context(), actor, c.Writer.Header().Get("X-Request-ID"), parent, versions)) {
			c.Status(http.StatusNoContent)
		}
	}))
}

func dictionaryFilters(c *gin.Context) (system.DictionaryQuery, bool) {
	page, pageErr := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, sizeErr := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	keyword, status := strings.TrimSpace(c.Query("keyword")), c.Query("status")
	if pageErr != nil || sizeErr != nil || page < 1 || page > 1_000_000 || size < 1 || size > 100 ||
		!validLogFilter(keyword, 100) || (status != "" && status != "ENABLED" && status != "DISABLED") {
		invalidDictionary(c)
		return system.DictionaryQuery{}, false
	}
	return system.DictionaryQuery{Page: page, Size: size, Keyword: keyword, Status: status}, true
}

func dictionaryText(value string) bool {
	return value != "" && validLogFilter(value, 100)
}

func dictionaryStatus(value string) string {
	if value == "" {
		return "ENABLED"
	}
	return value
}

func dictionaryID(c *gin.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id < 1 {
		invalidDictionary(c)
		return 0, false
	}
	return id, true
}

func dictionaryItemIDs(c *gin.Context) (int64, int64, bool) {
	parent, ok := dictionaryID(c, "id")
	if !ok {
		return 0, 0, false
	}
	id, ok := dictionaryID(c, "itemID")
	return parent, id, ok
}

func dictionaryVersion(c *gin.Context) (int64, bool) {
	version, err := strconv.ParseInt(c.Query("version"), 10, 64)
	if err != nil || version < 1 {
		invalidDictionary(c)
		return 0, false
	}
	return version, true
}

func bindDictionaryPatch(c *gin.Context, origin string, item bool) (system.DictionaryPatch, bool) {
	var input struct {
		Version   int64           `json:"version" binding:"required,min=1"`
		Code      json.RawMessage `json:"code"`
		Value     json.RawMessage `json:"value"`
		Name      json.RawMessage `json:"name"`
		Label     json.RawMessage `json:"label"`
		Status    json.RawMessage `json:"status"`
		SortOrder json.RawMessage `json:"sort_order"`
	}
	if !bindJSON(c, origin, &input) {
		return system.DictionaryPatch{}, false
	}
	if len(input.Code) != 0 || len(input.Value) != 0 ||
		item && len(input.Name) != 0 || !item && (len(input.Label) != 0 || len(input.SortOrder) != 0) {
		invalidDictionary(c)
		return system.DictionaryPatch{}, false
	}
	patch := system.DictionaryPatch{Version: input.Version}
	for _, field := range []struct {
		raw json.RawMessage
		dst **string
	}{{input.Name, &patch.Name}, {input.Label, &patch.Label}, {input.Status, &patch.Status}} {
		if len(field.raw) == 0 {
			continue
		}
		if json.Unmarshal(field.raw, field.dst) != nil || *field.dst == nil {
			invalidDictionary(c)
			return patch, false
		}
		value := strings.TrimSpace(**field.dst)
		**field.dst = value
		if !dictionaryText(value) {
			invalidDictionary(c)
			return patch, false
		}
	}
	if patch.Status != nil && *patch.Status != "ENABLED" && *patch.Status != "DISABLED" ||
		len(input.SortOrder) != 0 && (json.Unmarshal(input.SortOrder, &patch.SortOrder) != nil || patch.SortOrder == nil || *patch.SortOrder < 0 || *patch.SortOrder > 999999) ||
		patch.Name == nil && patch.Label == nil && patch.SortOrder == nil && patch.Status == nil {
		invalidDictionary(c)
		return patch, false
	}
	return patch, true
}

func invalidDictionary(c *gin.Context) {
	writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "字典字段不符合要求")
}

func dictionaryError(c *gin.Context, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, auth.ErrSession):
		unauthorized(c)
	case errors.Is(err, auth.ErrForbidden):
		writeError(c, http.StatusForbidden, "FORBIDDEN", "没有执行该操作的权限")
	case errors.Is(err, system.ErrDictionaryNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "字典或明细不存在")
	case errors.Is(err, system.ErrDictionaryConflict):
		writeError(c, http.StatusConflict, "DUPLICATE_DICTIONARY_KEY", "字典编码或明细值已存在")
	case errors.Is(err, system.ErrDictionaryVersion):
		writeError(c, http.StatusConflict, "VERSION_CONFLICT", "记录已被更新，请刷新后重试")
	case errors.Is(err, system.ErrDictionaryInUse):
		writeError(c, http.StatusConflict, "RESOURCE_IN_USE", "请先删除该字典的明细")
	default:
		unavailable(c)
	}
	return false
}
