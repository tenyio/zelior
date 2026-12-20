package httpapi

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/system"
	"zelior/internal/verification"
)

type smsCodeRequest struct {
	Phone   string `json:"phone" binding:"required,max=32"`
	Purpose string `json:"purpose" binding:"required,oneof=login register recover"`
}
type SMSCredentials struct {
	Phone string `json:"phone" binding:"required,max=32"`
	Code  string `json:"code" binding:"required,numeric,min=4,max=8"`
}
type smsRecoveryRequest struct {
	SMSCredentials
	Password string `json:"password" binding:"required,min=10,max=128"`
}
type smsRegistrationRequest struct {
	SMSCredentials
	Username string `json:"username" binding:"required,max=64"`
	Password string `json:"password" binding:"required,min=10,max=128"`
}

func registerSMSAuth(router *gin.Engine, s Services, origin string) {
	api := router.Group("/api/v1/auth")
	// @Summary 获取登录、注册或找回密码的短信验证码
	// @Tags 认证与会话
	// @Accept json
	// @Param body body smsCodeRequest true "手机号和用途"
	// @Success 200 {object} swaggerData "再次发送间隔"
	// @Failure 400 {object} apiErrorResponse "号码无效"
	// @Failure 403 {object} apiErrorResponse "渠道未开启或来源不受信任"
	// @Failure 429 {object} apiErrorResponse "发送过于频繁"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/auth/sms-code [post]
	api.POST("/sms-code", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var in smsCodeRequest
		if !bindJSON(c, origin, &in) {
			return
		}
		err := s.Users.SendSMSCode(c.Request.Context(), in.Purpose, in.Phone, c.ClientIP())
		if err != nil {
			if !emailError(c, err) {
				unavailable(c)
			}
			return
		}
		c.JSON(200, gin.H{"data": gin.H{"interval": 60}})
	})
	// @Summary 通过已验证的手机号和短信验证码重置密码
	// @Tags 认证与会话
	// @Accept json
	// @Param body body smsRecoveryRequest true "手机号、验证码和新密码"
	// @Success 204 "密码已重置，原会话失效"
	// @Failure 400 {object} apiErrorResponse "参数或验证码无效"
	// @Failure 403 {object} apiErrorResponse "短信找回未开启或来源不受信任"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/auth/sms-recover [post]
	api.POST("/sms-recover", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var in smsRecoveryRequest
		if !bindJSON(c, origin, &in) {
			return
		}
		start := time.Now()
		err := s.Users.RecoverPasswordBySMS(c.Request.Context(), c.Writer.Header().Get("X-Request-ID"), in.Phone, in.Code, in.Password)
		finishAccountWrite(c, s.OperationLogs, "account:recover", start, err)
	})

	// @Summary 通过手机号和验证码注册普通账号
	// @Tags 认证与会话
	// @Accept json
	// @Param body body smsRegistrationRequest true "注册资料"
	// @Success 204 "注册成功"
	// @Failure 400 {object} apiErrorResponse "注册资料或验证码无效"
	// @Failure 403 {object} apiErrorResponse "注册未开启或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "账号或手机号已使用"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/auth/sms-register [post]
	api.POST("/sms-register", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var in smsRegistrationRequest
		if !bindJSON(c, origin, &in) {
			return
		}
		in.Username = strings.TrimSpace(in.Username)
		if in.Username == "" || strings.Contains(in.Username, "@") || !validLogFilter(in.Username, 64) {
			writeError(c, 400, "INVALID_USERNAME", "请输入不含 @ 的账号")
			return
		}
		start := time.Now()
		err := s.Users.RegisterPhone(c.Request.Context(), c.Writer.Header().Get("X-Request-ID"), in.Username, in.Phone, in.Code, in.Password)
		finishAccountWrite(c, s.OperationLogs, "account:register", start, err)
	})
	// @Summary 已验证手机号使用短信验证码登录
	// @Tags 认证与会话
	// @Accept json
	// @Param body body SMSCredentials true "手机号和验证码"
	// @Success 200 {object} swaggerData{data=auth.LoginResult}
	// @Failure 400 {object} apiErrorResponse "号码或验证码无效"
	// @Failure 403 {object} apiErrorResponse "登录未开启或来源不受信任"
	// @Failure 429 {object} apiErrorResponse "登录过于频繁"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/auth/sms-login [post]
	api.POST("/sms-login", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var in SMSCredentials
		if !bindJSON(c, origin, &in) {
			return
		}
		ctx := c.Request.Context()
		ip := c.ClientIP()
		start := time.Now()
		reason := "SERVICE_UNAVAILABLE"
		event := system.LoginLog{Username: "短信登录", IPAddress: normalizeLoginIP(ip), Result: "FAILURE", Reason: &reason}
		defer func() { recordLoginAudit(c, s.Users, event, start) }()
		number, err := system.NormalizePhone(in.Phone, true)
		if err != nil {
			reason = "INVALID_PHONE"
			emailError(c, system.ErrPhoneFormat)
			return
		}
		key, retry, err := s.LoginLimiter.Reserve(ctx, ip, "sms:"+number)
		if err != nil {
			unavailable(c)
			return
		}
		if retry > 0 {
			event.Result = "RATE_LIMITED"
			reason = "RATE_LIMITED"
			c.Header("Retry-After", strconv.Itoa(retry))
			writeError(c, 429, "RATE_LIMITED", "登录次数过多，请稍后重试")
			return
		}
		actor, err := s.Users.VerifySMSLogin(ctx, number, in.Code)
		if errors.Is(err, verification.ErrInvalid) {
			reason = "INVALID_SMS_CODE"
			emailError(c, err)
			return
		}
		defer func() {
			clean, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
			defer stop()
			if e := s.LoginLimiter.Release(clean, key); e != nil {
				_ = c.Error(e)
			}
		}()
		if err != nil {
			if !emailError(c, err) {
				unavailable(c)
			} else {
				reason = c.GetString(operationErrorCodeKey)
			}
			return
		}
		event.UserID = &actor.ID
		event.Username = actor.Username
		result, err := s.Auth.IssueSession(auth.WithDevice(ctx, c.Request.UserAgent(), event.IPAddress), actor)
		if err != nil {
			unavailable(c)
			return
		}
		rememberBrowser(c, result.SessionID, origin)
		event.Result = "SUCCESS"
		event.Reason = nil
		c.JSON(200, gin.H{"data": result})
	})
}
