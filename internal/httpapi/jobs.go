package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/system"
)

func RegisterJobs(router *gin.Engine, service *auth.Service, jobs system.Jobs, origin string, log *slog.Logger) {
	// @Summary 查询定时任务
	// @Tags 任务管理
	// @Description 所需权限：system:job:list
	// @Security BearerAuth
	// @Produce json
	// @Success 200 {object} swaggerData{data=[]system.ScheduledJob}
	// @Failure 401 {object} apiErrorResponse
	// @Failure 403 {object} apiErrorResponse
	// @Failure 503 {object} apiErrorResponse
	// @Router /api/v1/jobs [get]
	router.GET("/api/v1/jobs", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		rows, err := jobs.List(c.Request.Context(), account)
		if !jobError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": rows})
		}
	}))
	// @Summary 更新定时任务
	// @Tags 任务管理
	// @Description 所需权限：system:job:update。Cron 使用 UTC+08:00 的五段表达式。
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param id path string true "任务 ID"
	// @Param body body system.JobPatch true "任务配置"
	// @Success 200 {object} swaggerData{data=system.ScheduledJob}
	// @Failure 400 {object} apiErrorResponse
	// @Failure 401 {object} apiErrorResponse
	// @Failure 403 {object} apiErrorResponse
	// @Failure 404 {object} apiErrorResponse
	// @Failure 409 {object} apiErrorResponse
	// @Failure 503 {object} apiErrorResponse
	// @Router /api/v1/jobs/{id} [patch]
	router.PATCH("/api/v1/jobs/:id", protectWrite(service, system.JobUpdate, "JOB", func(c *gin.Context, account auth.Account, _ string) {
		id, ok := jobID(c)
		if !ok {
			return
		}
		var input system.JobPatch
		if !bindJSON(c, origin, &input) {
			return
		}
		row, err := jobs.Update(c.Request.Context(), account, c.Writer.Header().Get("X-Request-ID"), id, input)
		if !jobError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": row})
		}
	}))
	// @Summary 手动执行一次任务
	// @Tags 任务管理
	// @Description 所需权限：system:job:run。执行结果记录到任务日志，Cron 计划保持原样。
	// @Security BearerAuth
	// @Produce json
	// @Param id path string true "任务 ID"
	// @Success 201 {object} swaggerData{data=system.JobRun}
	// @Failure 400 {object} apiErrorResponse
	// @Failure 401 {object} apiErrorResponse
	// @Failure 403 {object} apiErrorResponse
	// @Failure 404 {object} apiErrorResponse
	// @Failure 409 {object} apiErrorResponse
	// @Failure 503 {object} apiErrorResponse
	// @Router /api/v1/jobs/{id}/run [post]
	router.POST("/api/v1/jobs/:id/run", protectWrite(service, system.JobExecute, "JOB", func(c *gin.Context, account auth.Account, _ string) {
		id, ok := jobID(c)
		if !ok {
			return
		}
		if incoming := c.GetHeader("Origin"); incoming != "" && !sameOrigin(incoming, origin) {
			writeError(c, http.StatusForbidden, "ORIGIN_DENIED", "请求来源不受信任")
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()
		requestID := c.Writer.Header().Get("X-Request-ID")
		run, runErr, err := jobs.RunOnce(ctx, account, requestID, id)
		if runErr != nil {
			log.Warn("manual job execution failed", "job_id", id, "request_id", requestID, "error", runErr)
		}
		if !jobError(c, err) {
			c.JSON(http.StatusCreated, gin.H{"data": run})
		}
	}))
	// @Summary 查询任务执行日志
	// @Tags 任务管理
	// @Description 所需权限：system:job:log:list
	// @Security BearerAuth
	// @Produce json
	// @Param id path string true "任务 ID"
	// @Param page query integer false "页码" default(1) minimum(1) maximum(1000000)
	// @Param page_size query integer false "每页记录数" default(20) minimum(1) maximum(100)
	// @Param source query string false "触发方式" Enums(SCHEDULED,MANUAL)
	// @Param status query string false "执行状态" Enums(SUCCEEDED,FAILED,SKIPPED)
	// @Success 200 {object} swaggerPage{data=[]system.JobRun}
	// @Failure 400 {object} apiErrorResponse
	// @Failure 401 {object} apiErrorResponse
	// @Failure 403 {object} apiErrorResponse
	// @Failure 404 {object} apiErrorResponse
	// @Failure 503 {object} apiErrorResponse
	// @Router /api/v1/jobs/{id}/runs [get]
	router.GET("/api/v1/jobs/:id/runs", protect(service, func(c *gin.Context, account auth.Account, _ string) {
		id, ok := jobID(c)
		if !ok {
			return
		}
		page, pageErr := strconv.Atoi(c.DefaultQuery("page", "1"))
		size, sizeErr := strconv.Atoi(c.DefaultQuery("page_size", "20"))
		source, status := c.Query("source"), c.Query("status")
		if pageErr != nil || sizeErr != nil || page < 1 || page > 1_000_000 || size < 1 || size > 100 ||
			(source != "" && source != system.JobScheduled && source != system.JobManual) ||
			(status != "" && status != "SUCCEEDED" && status != "FAILED" && status != "SKIPPED") {
			writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "执行日志查询参数不符合要求")
			return
		}
		rows, total, err := jobs.Runs(c.Request.Context(), account, id, system.JobRunQuery{Page: page, Size: size, Source: source, Status: status})
		if !jobError(c, err) {
			c.JSON(http.StatusOK, gin.H{"data": rows, "total": total, "page": page, "page_size": size})
		}
	}))
}

func jobID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "任务 ID 不符合要求")
		return 0, false
	}
	return id, true
}

func jobError(c *gin.Context, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, auth.ErrSession):
		unauthorized(c)
	case errors.Is(err, auth.ErrForbidden):
		writeError(c, http.StatusForbidden, "FORBIDDEN", "没有权限执行任务管理操作")
	case errors.Is(err, system.ErrJobCron):
		writeError(c, http.StatusBadRequest, "INVALID_CRON", "Cron 表达式无效，请输入可执行的五段表达式")
	case errors.Is(err, system.ErrJobMissing):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "任务不存在")
	case errors.Is(err, system.ErrJobVersion):
		writeError(c, http.StatusConflict, "VERSION_CONFLICT", "任务已被修改，请刷新后重试")
	case errors.Is(err, system.ErrJobBusy):
		writeError(c, http.StatusConflict, "JOB_BUSY", "任务正在执行或更新，请稍后重试")
	default:
		unavailable(c)
	}
	return true
}
