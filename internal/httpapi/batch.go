package httpapi

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/openplatform"
	"zelior/internal/system"
)

type batchItem struct {
	ID      string `json:"id" binding:"required"`
	Version int64  `json:"version" binding:"required,min=1"`
}

type batchDeleteRequest struct {
	Items []batchItem `json:"items" binding:"required,min=1,max=100,dive"`
}

type batchStatusRequest struct {
	Items  []batchItem `json:"items" binding:"required,min=1,max=100,dive"`
	Status string      `json:"status" binding:"required,oneof=ENABLED DISABLED" enums:"ENABLED,DISABLED"`
}

type batchDeleteFunc func(context.Context, auth.Account, string, map[int64]int64) error
type batchStatusFunc func(context.Context, auth.Account, string, map[int64]int64, string) error
type batchErrorFunc func(*gin.Context, error) bool

func batchVersions(c *gin.Context, items []batchItem) map[int64]int64 {
	versions := make(map[int64]int64, len(items))
	for _, item := range items {
		id, err := strconv.ParseInt(item.ID, 10, 64)
		if err != nil || id < 1 || versions[id] != 0 {
			writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "请选择不重复的有效记录")
			return nil
		}
		versions[id] = item.Version
	}
	return versions
}

func openBatchError(c *gin.Context, err error) bool {
	openAdminResponse(c, http.StatusNoContent, nil, err)
	return err != nil
}

func registerBatches(router *gin.Engine, s Services, origin string) {
	registerDelete := func(path, operation, target string, run batchDeleteFunc, fail batchErrorFunc) {
		router.POST("/api/v1/"+path+"/batch-delete", protectWrite(s.Auth, operation, target, func(c *gin.Context, actor auth.Account, _ string) {
			var input batchDeleteRequest
			if !bindJSON(c, origin, &input) {
				return
			}
			versions := batchVersions(c, input.Items)
			if versions == nil {
				return
			}
			if err := run(c.Request.Context(), actor, c.Writer.Header().Get("X-Request-ID"), versions); err != nil {
				fail(c, err)
				return
			}
			c.Status(http.StatusNoContent)
		}))
	}
	registerStatus := func(path, operation, target string, run batchStatusFunc, fail batchErrorFunc) {
		router.POST("/api/v1/"+path+"/batch-status", protectWrite(s.Auth, operation, target, func(c *gin.Context, actor auth.Account, _ string) {
			var input batchStatusRequest
			if !bindJSON(c, origin, &input) {
				return
			}
			versions := batchVersions(c, input.Items)
			if versions == nil {
				return
			}
			if err := run(c.Request.Context(), actor, c.Writer.Header().Get("X-Request-ID"), versions, input.Status); err != nil {
				fail(c, err)
				return
			}
			c.Status(http.StatusNoContent)
		}))
	}

	// @Summary 批量启用或停用用户
	// @Tags 用户管理
	// @Description system:user:update。1 至 100 个不同 ID 和版本，任一失败整批回滚。
	// @Security BearerAuth
	// @Accept json
	// @Param body body batchStatusRequest true "批量操作"
	// @Success 204 "操作成功"
	// @Failure 400,401,403,404,409,503 {object} apiErrorResponse
	// @Router /api/v1/users/batch-status [post]
	registerStatus("users", system.UserUpdate, "USER", s.Users.BatchStatus, userError)
	// @Summary 批量删除用户
	// @Tags 用户管理
	// @Description system:user:delete。1 至 100 个不同 ID 和版本，任一失败整批回滚。
	// @Security BearerAuth
	// @Accept json
	// @Param body body batchDeleteRequest true "批量操作"
	// @Success 204 "操作成功"
	// @Failure 400,401,403,404,409,503 {object} apiErrorResponse
	// @Router /api/v1/users/batch-delete [post]
	registerDelete("users", system.UserDelete, "USER", s.Users.BatchDelete, userError)
	// @Summary 批量启用或停用角色
	// @Tags 角色管理
	// @Description system:role:update。1 至 100 个不同 ID 和版本，任一失败整批回滚。
	// @Security BearerAuth
	// @Accept json
	// @Param body body batchStatusRequest true "批量操作"
	// @Success 204 "操作成功"
	// @Failure 400,401,403,404,409,503 {object} apiErrorResponse
	// @Router /api/v1/roles/batch-status [post]
	registerStatus("roles", system.RoleUpdate, "ROLE", s.Roles.BatchStatus, roleError)
	// @Summary 批量删除角色
	// @Tags 角色管理
	// @Description system:role:delete。1 至 100 个不同 ID 和版本，任一失败整批回滚。
	// @Security BearerAuth
	// @Accept json
	// @Param body body batchDeleteRequest true "批量操作"
	// @Success 204 "操作成功"
	// @Failure 400,401,403,404,409,503 {object} apiErrorResponse
	// @Router /api/v1/roles/batch-delete [post]
	registerDelete("roles", system.RoleDelete, "ROLE", s.Roles.BatchDelete, roleError)
	// @Summary 批量启用或停用字典
	// @Tags 字典管理
	// @Description system:dict:update。1 至 100 个不同 ID 和版本，任一失败整批回滚。
	// @Security BearerAuth
	// @Accept json
	// @Param body body batchStatusRequest true "批量操作"
	// @Success 204 "操作成功"
	// @Failure 400,401,403,404,409,503 {object} apiErrorResponse
	// @Router /api/v1/dict-types/batch-status [post]
	registerStatus("dict-types", system.DictionaryUpdate, "DICT_TYPE", s.Dictionaries.BatchStatus, dictionaryError)
	// @Summary 批量删除字典
	// @Tags 字典管理
	// @Description system:dict:delete。1 至 100 个不同 ID 和版本，任一失败整批回滚。
	// @Security BearerAuth
	// @Accept json
	// @Param body body batchDeleteRequest true "批量操作"
	// @Success 204 "操作成功"
	// @Failure 400,401,403,404,409,503 {object} apiErrorResponse
	// @Router /api/v1/dict-types/batch-delete [post]
	registerDelete("dict-types", system.DictionaryDelete, "DICT_TYPE", s.Dictionaries.BatchDelete, dictionaryError)
	// @Summary 批量删除参数
	// @Tags 参数管理
	// @Description system:parameter:delete。1 至 100 个不同 ID 和版本，任一失败整批回滚。
	// @Security BearerAuth
	// @Accept json
	// @Param body body batchDeleteRequest true "批量操作"
	// @Success 204 "操作成功"
	// @Failure 400,401,403,404,409,503 {object} apiErrorResponse
	// @Router /api/v1/parameters/batch-delete [post]
	registerDelete("parameters", system.ParameterDelete, "PARAMETER", s.Parameters.BatchDelete, parameterError)
	// @Summary 批量启用或停用定时任务
	// @Tags 定时任务管理
	// @Description system:job:update。1 至 100 个不同 ID 和版本，任一失败整批回滚。
	// @Security BearerAuth
	// @Accept json
	// @Param body body batchStatusRequest true "批量操作"
	// @Success 204 "操作成功"
	// @Failure 400,401,403,404,409,503 {object} apiErrorResponse
	// @Router /api/v1/jobs/batch-status [post]
	registerStatus("jobs", system.JobUpdate, "JOB", s.Jobs.BatchStatus, jobError)
	// @Summary 批量启用或停用开放平台应用
	// @Tags 开放平台应用管理
	// @Description 仅超级管理员。1 至 100 个不同 ID 和版本，任一失败整批回滚。
	// @Security BearerAuth
	// @Accept json
	// @Param body body batchStatusRequest true "批量操作"
	// @Success 204 "操作成功"
	// @Failure 400,401,403,404,409,503 {object} apiErrorResponse
	// @Router /api/v1/open-applications/batch-status [post]
	registerStatus("open-applications", openplatform.SaveApplicationOperation, "OPEN_APPLICATION", s.OpenRegistry.BatchStatus, openBatchError)
	// @Summary 批量删除开放平台应用
	// @Tags 开放平台应用管理
	// @Description 仅超级管理员。1 至 100 个不同 ID 和版本，任一失败整批回滚。
	// @Security BearerAuth
	// @Accept json
	// @Param body body batchDeleteRequest true "批量操作"
	// @Success 204 "操作成功"
	// @Failure 400,401,403,404,409,503 {object} apiErrorResponse
	// @Router /api/v1/open-applications/batch-delete [post]
	registerDelete("open-applications", openplatform.DeleteApplicationOperation, "OPEN_APPLICATION", s.OpenRegistry.BatchDelete, openBatchError)
	// @Summary 批量启用或停用字典明细
	// @Tags 字典明细管理
	// @Description system:dict:update。1 至 100 个不同 ID 和版本，任一失败整批回滚。
	// @Security BearerAuth
	// @Accept json
	// @Param id path string true "字典 ID"
	// @Param body body batchStatusRequest true "批量操作"
	// @Success 204 "操作成功"
	// @Failure 400,401,403,404,409,503 {object} apiErrorResponse
	// @Router /api/v1/dict-types/{id}/items/batch-status [post]
	router.POST("/api/v1/dict-types/:id/items/batch-status", protectWrite(s.Auth, system.DictionaryUpdate, "DICT_TYPE", func(c *gin.Context, actor auth.Account, _ string) {
		parent, ok := dictionaryID(c, "id")
		var input batchStatusRequest
		if !ok || !bindJSON(c, origin, &input) {
			return
		}
		versions := batchVersions(c, input.Items)
		if versions == nil {
			return
		}
		if dictionaryError(c, s.Dictionaries.BatchItemStatus(c.Request.Context(), actor, c.Writer.Header().Get("X-Request-ID"), parent, versions, input.Status)) {
			c.Status(http.StatusNoContent)
		}
	}))
}
