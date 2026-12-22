package httpapi

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/system"
	"zelior/internal/verification"
)

type emailOptions struct {
	SMS          system.SMSOptions         `json:"sms"`
	Available    bool                      `json:"available"`
	Registration bool                      `json:"registration"`
	Domains      []system.DictionaryOption `json:"domains"`
}
type emailCodeRequest struct {
	Email   string `json:"email" binding:"required,max=254"`
	Purpose string `json:"purpose" binding:"required,oneof=register recover"`
}
type bindCodeRequest struct {
	Purpose string `json:"purpose" binding:"omitempty,oneof=bind change-password"`
	Email   string `json:"email" binding:"required,max=254"`
}
type EmailCredentials struct {
	Email    string `json:"email" binding:"required,max=254"`
	Code     string `json:"code" binding:"required,len=6,numeric"`
	Password string `json:"password" binding:"required,min=10,max=128"`
}
type registrationRequest struct {
	EmailCredentials
	Username string `json:"username" binding:"required,max=64"`
}

func emailError(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, system.ErrReservedName):
		writeError(c, 400, "RESERVED_NAME", "该用户名或显示名称已保留，请换一个名称。")
	case errors.Is(err, system.ErrSMSClosed):
		writeError(c, 403, "SMS_UNAVAILABLE", "当前未开放此短信验证方式，请刷新后重试")
	case errors.Is(err, system.ErrPhoneFormat):
		writeError(c, 400, "INVALID_PHONE", "请输入有效的手机号并检查区号")
	case errors.Is(err, system.ErrPhoneConflict):
		writeError(c, 409, "PHONE_CONFLICT", "账号或手机号已被使用，请更换后重新获取验证码")
	case errors.Is(err, system.ErrDelivery):
		writeError(c, 503, "DELIVERY_FAILED", "短信服务暂不可用，请稍后重试")
	case errors.Is(err, verification.ErrLimited):
		writeError(c, 429, "CODE_LIMIT", "发送过于频繁，请稍后重试")
	case errors.Is(err, verification.ErrInvalid):
		writeError(c, 400, "CODE_INVALID", "验证码无效或已过期")
	case errors.Is(err, system.ErrRegistrationClosed):
		writeError(c, 403, "REGISTRATION_CLOSED", "当前未开放注册")
	case errors.Is(err, system.ErrProfileEmailDomain):
		writeError(c, 400, "PROFILE_EMAIL_DOMAIN_INVALID", "请输入有效邮箱并选择已启用的邮箱后缀")
	case errors.Is(err, system.ErrEmailConflict):
		writeError(c, 409, "ACCOUNT_CONFLICT", "账号或邮箱不可用，请更换后重新获取验证码")
	case errors.Is(err, system.ErrMailUnavailable):
		writeError(c, 503, "MAIL_UNAVAILABLE", "邮件服务暂不可用，请稍后重试")
	default:
		return false
	}
	return true
}

func registerEmail(router *gin.Engine, s Services, origin string) {
	api := router.Group("/api/v1")
	u := s.Users
	// @Summary 获取邮箱及短信登录注册状态和可选后缀
	// @Success 200 {object} swaggerData{data=emailOptions}
	// @Router /api/v1/auth/email-options [get]
	api.GET("/auth/email-options", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		ctx := c.Request.Context()
		out := emailOptions{Available: u.MailAvailable(ctx), Domains: []system.DictionaryOption{}}
		var err error
		out.SMS, err = u.SMSOptions(ctx)
		if err != nil {
			unavailable(c)
			return
		}
		enabled, err := u.RegistrationAvailable(ctx)
		if err != nil {
			unavailable(c)
			return
		}
		if enabled {
			domains, err := s.Dictionaries.Options(ctx, system.ProfileEmailDomainDictionary)
			if err != nil && !errors.Is(err, system.ErrDictionaryNotFound) {
				unavailable(c)
				return
			}
			if len(domains) > 0 {
				out.Domains = domains
				out.Registration = true
			}
		}
		c.JSON(200, gin.H{"data": out})
	})
	send := func(c *gin.Context, purpose, email string, actor auth.Account) {
		interval, err := u.SendCode(c.Request.Context(), s.Settings, purpose, email, c.ClientIP(), actor)
		if err != nil {
			if !emailError(c, err) {
				unavailable(c)
			}
			return
		}
		c.JSON(200, gin.H{"data": gin.H{"interval": interval}})
	}
	// @Summary 申请注册或找回密码验证码
	// @Param body body emailCodeRequest true "邮箱及用途"
	// @Success 200 {object} swaggerData
	// @Router /api/v1/auth/email-code [post]
	api.POST("/auth/email-code", func(c *gin.Context) {
		var req emailCodeRequest
		if bindJSON(c, origin, &req) {
			send(c, req.Purpose, req.Email, auth.Account{})
		}
	})
	// @Summary 申请绑定邮箱或修改密码验证码
	// @Security BearerAuth
	// @Param body body bindCodeRequest true "邮箱"
	// @Success 200 {object} swaggerData
	// @Router /api/v1/me/email-code [post]
	api.POST("/me/email-code", protect(s.Auth, func(c *gin.Context, actor auth.Account, _ string) {
		var req bindCodeRequest
		if bindJSON(c, origin, &req) {
			if req.Purpose == system.PasswordChange {
				if !actor.EmailVerified || actor.Email == "" {
					writeError(c, 400, "EMAIL_REQUIRED", "请先在个人资料中绑定并验证邮箱。")
					return
				}
				if !strings.EqualFold(actor.Email, req.Email) {
					writeError(c, 400, "EMAIL_CHANGED", "邮箱已变更，请刷新页面。")
					return
				}
				send(c, system.PasswordChange, actor.Email, actor)
				return
			}
			send(c, system.Bind, req.Email, actor)
		}
	}))
	// @Summary 验证邮箱并注册普通用户
	// @Param body body registrationRequest true "注册资料"
	// @Success 204 "注册成功"
	// @Router /api/v1/auth/register [post]
	api.POST("/auth/register", func(c *gin.Context) {
		var req registrationRequest
		if !bindJSON(c, origin, &req) {
			return
		}
		req.Username = strings.TrimSpace(req.Username)
		if req.Username == "" || strings.Contains(req.Username, "@") || !validLogFilter(req.Username, 64) {
			writeError(c, 400, "INVALID_USERNAME", "请输入不含 @ 的账号")
			return
		}
		start := time.Now()
		err := u.RegisterAccount(c.Request.Context(), c.Writer.Header().Get("X-Request-ID"), req.Username, req.Email, req.Code, req.Password)
		finishAccountWrite(c, s.OperationLogs, "account:register", start, err)
	})
	// @Summary 使用已验证邮箱重置密码
	// @Param body body EmailCredentials true "验证码和新密码"
	// @Success 204 "重置成功"
	// @Router /api/v1/auth/recover [post]
	api.POST("/auth/recover", func(c *gin.Context) {
		var req EmailCredentials
		if !bindJSON(c, origin, &req) {
			return
		}
		start := time.Now()
		err := u.RecoverPassword(c.Request.Context(), c.Writer.Header().Get("X-Request-ID"), req.Email, req.Code, req.Password)
		finishAccountWrite(c, s.OperationLogs, "account:recover", start, err)
	})
}

func finishAccountWrite(c *gin.Context, logs system.OperationLogs, op string, start time.Time, err error) {
	defer invalidateWorkspace(c, op, err == nil)
	if err == nil {
		c.Status(204)
		return
	}
	if errors.Is(err, system.ErrActivation) {
		writeError(c, 401, "INVALID_ACTIVATION", "激活信息不正确或已过期")
	} else if !emailError(c, err) {
		unavailable(c)
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), time.Second)
	defer cancel()
	code := c.GetString(operationErrorCodeKey)
	if logs.DB != nil && logs.RecordFailure(ctx, system.OperationLog{RequestID: c.Writer.Header().Get("X-Request-ID"), OperationCode: op, TargetType: "USER", ErrorCode: &code, DurationMS: time.Since(start).Milliseconds()}) != nil {
		c.Set(operationAuditFailedKey, true)
	}
}
