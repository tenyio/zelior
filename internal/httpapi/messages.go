package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/system"
)

func registerMessages(router *gin.Engine, service *auth.Service, users system.Users, origin string) {
	const path = "/api/v1/me/messages"
	// @Summary 获取本人的站内消息
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Produce json
	// @Param status query string false "消息状态" Enums(all,unread,read)
	// @Param page query int false "页码"
	// @Param page_size query int false "每页条数"
	// @Param selected query string false "同时返回本人的指定消息"
	// @Success 200 {object} swaggerData{data=system.Inbox} "消息列表"
	// @Failure 400 {object} apiErrorResponse "查询参数无效"
	// @Failure 401 {object} apiErrorResponse "会话过期"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/me/messages [get]
	router.GET(path, protect(service, func(c *gin.Context, actor auth.Account, _ string) {
		page, pErr := strconv.Atoi(c.DefaultQuery("page", "1"))
		size, sErr := strconv.Atoi(c.DefaultQuery("page_size", "20"))
		id, idErr := strconv.ParseInt(c.DefaultQuery("selected", "0"), 10, 64)
		status := c.DefaultQuery("status", "all")
		if pErr != nil || sErr != nil || idErr != nil || page < 1 || page > 1000000 || size < 1 || size > 100 || id < 0 || (status != "all" && status != "unread" && status != "read") {
			writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "消息查询参数无效")
			return
		}
		data, err := users.Messages(c.Request.Context(), actor, status, page, size, id)
		if !userError(c, err) {
			c.Header("Cache-Control", "no-store")
			c.JSON(http.StatusOK, gin.H{"data": data})
		}
	}))
	change := func(op string) gin.HandlerFunc {
		return protectWrite(service, op, "MESSAGE", func(c *gin.Context, actor auth.Account, _ string) {
			var input messageChange
			if !bindJSON(c, origin, &input) {
				return
			}
			ids, ok := parseDistinctIDs(input.IDs)
			switch {
			case ok && len(ids) > 0 && input.ID == 0 && input.ThroughID == 0:
			case input.ID > 0 && input.IDs == nil && input.ThroughID == 0:
				ids = []int64{input.ID}
			case op == system.MessageRead && input.ThroughID > 0 && input.ID == 0 && input.IDs == nil:
			default:
				writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "请选择有效的消息")
				return
			}
			err := users.ChangeMessages(c.Request.Context(), actor, c.Writer.Header().Get("X-Request-ID"), op, ids, input.ThroughID)
			if errors.Is(err, system.ErrMessageNotFound) {
				writeError(c, http.StatusNotFound, "NOT_FOUND", "消息不存在或已过期，请刷新后重试。")
				return
			}
			if !userError(c, err) {
				c.Status(http.StatusNoContent)
			}
		})
	}
	// @Summary 标为已读：本人选中的通知
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param body body messageChange true "传 id 或 ids，最多 100 条，全部已读传 through_id"
	// @Success 204 "操作完成"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话过期"
	// @Failure 403 {object} apiErrorResponse "来源不受信任"
	// @Failure 404 {object} apiErrorResponse "消息不存在"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/me/messages/read [patch]
	router.PATCH(path+"/read", change(system.MessageRead))

	// @Summary 标为未读：本人选中的通知
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param body body messageChange true "传 id 或 ids，最多 100 条"
	// @Success 204 "操作完成"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话过期"
	// @Failure 403 {object} apiErrorResponse "来源不受信任"
	// @Failure 404 {object} apiErrorResponse "消息不存在"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/me/messages/unread [patch]
	router.PATCH(path+"/unread", change(system.MessageUnread))

	// @Summary 删除本人选中的通知
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param body body messageChange true "传 id 或 ids，最多 100 条"
	// @Success 204 "操作完成"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话过期"
	// @Failure 403 {object} apiErrorResponse "来源不受信任"
	// @Failure 404 {object} apiErrorResponse "消息不存在"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/me/messages [delete]
	router.DELETE(path, change(system.MessageDelete))

}

type messageChange struct {
	ID        int64    `json:"id,string,omitempty" binding:"min=0"`
	IDs       []string `json:"ids,omitempty" binding:"omitempty,min=1,max=100"`
	ThroughID int64    `json:"through_id,string,omitempty" binding:"min=0"`
}
