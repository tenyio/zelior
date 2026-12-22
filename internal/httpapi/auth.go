package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/requestlog"
	"zelior/internal/system"
)

type setupState struct {
	Site        *system.SiteInfo  `json:"site,omitempty"`
	LoginLogo   string            `json:"login_logo,omitempty"`
	Initialized bool              `json:"initialized"`
	Theme       *system.AuthTheme `json:"theme,omitempty"`
}

type accountAccess struct {
	auth.Access
	Revision   string            `json:"revision"`
	UISettings system.UISettings `json:"ui_settings"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type apiErrorResponse struct {
	Error     apiError `json:"error"`
	RequestID string   `json:"request_id"`
}

type loginRequest struct {
	Username string `json:"username" binding:"required,max=254"`
	Password string `json:"password" binding:"required,max=128"`
}

type activationRequest struct {
	Username string `json:"username" binding:"required,max=64"`
	Code     string `json:"code" binding:"required,min=26,max=128,alphanum"`
	Next     string `json:"new_password" binding:"required,min=10,max=128"`
}

type changePasswordRequest struct {
	EmailCode string `json:"email_code" binding:"required,len=6,numeric"`
	Current   string `json:"current_password" binding:"required,max=128"`
	Next      string `json:"new_password" binding:"required,min=10,max=128"`
}

type profileRequest struct {
	DisplayName     *string         `json:"display_name" binding:"omitempty,max=100"`
	Bio             *string         `json:"bio" binding:"omitempty,max=500"`
	LinkIcons       *[]string       `json:"profile_link_icons" binding:"omitempty,max=10"`
	Links           *[]string       `json:"profile_links" binding:"omitempty,max=10"`
	EmailCode       string          `json:"email_code" binding:"omitempty,len=6,numeric"`
	CurrentPassword string          `json:"current_password" binding:"omitempty,max=128"`
	Email           *string         `json:"email" binding:"omitempty,max=254"`
	Birthday        *string         `json:"birthday" binding:"omitempty,max=10" format:"date"`
	PhoneCode       string          `json:"phone_code" binding:"omitempty,numeric,min=4,max=8"`
	PhoneNumber     *string         `json:"phone_number" binding:"omitempty,max=32"`
	Location        *string         `json:"location" binding:"omitempty,max=100"`
	Username        json.RawMessage `json:"username" swaggerignore:"true"`
}

var phoneNumberPattern = regexp.MustCompile(`^\+?[0-9][0-9 ()-]*[0-9]$`)

func (p profileRequest) validateContactDetails() string {
	if p.Email != nil {
		value := strings.TrimSpace(*p.Email)
		if value != "" {
			address, err := mail.ParseAddress(value)
			if len(value) > 254 || err != nil || address.Address != value {
				return "请输入有效的邮箱地址"
			}
		}
		*p.Email = value
	}
	if p.Birthday != nil {
		value := strings.TrimSpace(*p.Birthday)
		if value != "" {
			date, err := time.Parse(time.DateOnly, value)
			today := time.Now().UTC().Add(8 * time.Hour).Format(time.DateOnly)
			if err != nil || date.Year() < 1 || value > today {
				return "生日须为有效日期，且不能晚于今天"
			}
		}
		*p.Birthday = value
	}
	if p.PhoneNumber != nil {
		value := strings.TrimSpace(*p.PhoneNumber)
		if value != "" {
			digits := 0
			for _, character := range value {
				if character >= '0' && character <= '9' {
					digits++
				}
			}
			if !phoneNumberPattern.MatchString(value) || digits < 7 || digits > 15 {
				return "请输入有效的手机号，可包含国际区号"
			}
		}
		*p.PhoneNumber = value
	}
	return ""
}

func RegisterAuth(router *gin.Engine, service *auth.Service, limiter auth.LoginLimiter, settings system.SettingsService, users system.Users, origin string) {
	if service != nil && service.AccessEvents == nil {
		service.AccessEvents = auth.NewAccessEvents()
	}
	api := router.Group("/api/v1")
	// @Summary 检查系统初始化状态并读取认证页主题
	// @Tags 认证与会话
	// @Produce json
	// @Success 200 {object} swaggerData{data=setupState} "操作成功"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/setup/status [get]
	api.GET("/setup/status", func(c *gin.Context) {
		initialized, err := service.Initialized(c.Request.Context())
		if err != nil {
			unavailable(c)
			return
		}
		state := setupState{Site: settings.SiteInfo(c.Request.Context()), Initialized: initialized, Theme: settings.AuthTheme(c.Request.Context())}
		if brand := settings.Brand(c.Request.Context()); brand != nil {
			state.LoginLogo = brand.LoginLogo
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"data": state})
	})
	// @Summary 初始化超级管理员
	// @Tags 认证与会话
	// @Accept json
	// @Produce json
	// @Param body body auth.SetupInput true "请求数据"
	// @Success 201 {object} swaggerData{data=setupState} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 409 {object} apiErrorResponse "资源冲突或版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/setup [post]
	api.POST("/setup", func(c *gin.Context) {
		var input auth.SetupInput
		if !bindJSON(c, origin, &input) {
			return
		}
		input.Username = strings.TrimSpace(input.Username)
		input.DisplayName = strings.TrimSpace(input.DisplayName)
		if input.Username == "" || input.DisplayName == "" {
			writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "初始化字段不能为空")
			return
		}
		err := service.Setup(c.Request.Context(), input)
		switch {
		case errors.Is(err, auth.ErrInitialized):
			writeError(c, http.StatusConflict, "ALREADY_INITIALIZED", "系统已初始化")
		case err != nil:
			unavailable(c)
		default:
			c.JSON(http.StatusCreated, gin.H{"data": setupState{Initialized: true}})
		}
	})
	// @Summary 登录并获取令牌
	// @Tags 认证与会话
	// @Accept json
	// @Produce json
	// @Param body body loginRequest true "请求数据"
	// @Success 200 {object} swaggerData{data=auth.LoginResult} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 429 {object} apiErrorResponse "请求过于频繁"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Header 429 {integer} Retry-After "重试等待秒数"
	// @Router /api/v1/auth/login [post]
	api.POST("/auth/login", func(c *gin.Context) {
		start := time.Now()
		ctx := c.Request.Context()
		defer requestlog.Record(ctx, requestlog.Handler, start)
		c.Header("Cache-Control", "no-store")
		var input loginRequest
		if !bindJSON(c, origin, &input) {
			return
		}
		username := strings.TrimSpace(input.Username)
		if username == "" || !validLogFilter(username, 254) || (!strings.Contains(username, "@") && !validLogFilter(username, 64)) {
			writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "账号不符合要求")
			return
		}
		ip := c.ClientIP()
		reason := "SERVICE_UNAVAILABLE"
		event := system.LoginLog{Username: username, IPAddress: normalizeLoginIP(ip), Result: "FAILURE", Reason: &reason}
		defer func() { recordLoginAudit(c, users, event, start) }()
		limitStart := time.Now()
		identity := username
		if strings.Contains(identity, "@") {
			identity = strings.ToLower(identity)
		}
		key, retry, err := limiter.Reserve(ctx, ip, identity)
		requestlog.Record(ctx, requestlog.LoginLimit, limitStart)
		if err != nil {
			unavailable(c)
			return
		}
		if retry > 0 {
			event.Result = "RATE_LIMITED"
			reason = "RATE_LIMITED"
			c.Header("Retry-After", strconv.Itoa(retry))
			writeError(c, http.StatusTooManyRequests, "RATE_LIMITED", "登录次数过多，请稍后重试")
			return
		}
		result, err := service.Login(auth.WithDevice(ctx, c.Request.UserAgent(), event.IPAddress), username, input.Password)
		if result.UserID != 0 {
			event.UserID = &result.UserID
		}
		if errors.Is(err, auth.ErrCredentials) {
			reason = result.Reason
			writeError(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "账号或密码错误")
			return
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		releaseStart := time.Now()
		releaseErr := limiter.Release(cleanup, key)
		requestlog.Record(ctx, requestlog.LoginLimit, releaseStart)
		if releaseErr != nil {
			_ = c.Error(releaseErr)
		}
		if err != nil {
			unavailable(c)
			return
		}
		rememberBrowser(c, result.SessionID, origin)
		event.Result, event.Reason = "SUCCESS", nil
		c.JSON(http.StatusOK, gin.H{"data": result})
	})
	// @Summary 使用一次性激活码设置个人密码
	// @Tags 认证与会话
	// @Accept json
	// @Param body body activationRequest true "激活信息"
	// @Success 204 "激活成功，请登录"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "激活信息无效或已过期"
	// @Failure 429 {object} apiErrorResponse "请求过于频繁"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/auth/activate [post]
	api.POST("/auth/activate", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var input activationRequest
		if !bindJSON(c, origin, &input) {
			return
		}
		username := strings.TrimSpace(input.Username)
		if username == "" || !validLogFilter(username, 64) {
			writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "账号不符合要求")
			return
		}
		start := time.Now()
		err := users.Activate(c.Request.Context(), c.Writer.Header().Get("X-Request-ID"), username, input.Code, input.Next)
		finishAccountWrite(c, system.OperationLogs{DB: users.DB}, system.AccountActivate, start, err)
		if err == nil {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), time.Second)
			defer cancel()
			if strings.Contains(username, "@") {
				username = strings.ToLower(username)
			}
			if err := limiter.ClearAccount(cleanup, username); err != nil {
				_ = c.Error(err)
			}
		}
	})
	// @Summary 获取当前账号
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Produce json
	// @Success 200 {object} swaggerData{data=auth.Account} "操作成功"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/me [get]
	api.GET("/me", protect(service, func(c *gin.Context, user auth.Account, _ string) {
		c.JSON(http.StatusOK, gin.H{"data": user})
	}))
	// @Summary 修改自己的个人资料
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Accept json
	// @Produce json
	// @Param body body profileRequest true "个人资料"
	// @Success 200 {object} swaggerData{data=auth.Account}
	// @Failure 400 {object} apiErrorResponse
	// @Failure 401 {object} apiErrorResponse
	// @Failure 403 {object} apiErrorResponse
	// @Failure 503 {object} apiErrorResponse
	// @Router /api/v1/me [patch]
	api.PATCH("/me", protectWrite(service, system.ProfileUpdate, "USER", func(c *gin.Context, user auth.Account, _ string) {
		var input profileRequest
		if !bindJSON(c, origin, &input) {
			return
		}
		if len(input.Username) > 0 {
			writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "登录账号不可修改")
			return
		}
		if input.DisplayName == nil && input.Bio == nil && input.Links == nil &&
			input.Email == nil && input.Birthday == nil && input.PhoneNumber == nil && input.Location == nil {
			writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "请选择要更新的资料字段")
			return
		}
		if input.DisplayName != nil {
			name := strings.TrimSpace(*input.DisplayName)
			if name == "" || !validLogFilter(name, 100) {
				writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "请填写 1 到 100 个字符的显示名称")
				return
			}
			input.DisplayName = &name
		}
		if message := input.validateContactDetails(); message != "" {
			writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", message)
			return
		}
		if input.Location != nil {
			*input.Location = strings.TrimSpace(*input.Location)
			if !validLogFilter(*input.Location, 100) {
				writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "所在地不符合要求")
				return
			}
		}
		if input.Bio != nil {
			*input.Bio = strings.TrimSpace(*input.Bio)
			if !validLogFilter(*input.Bio, 500) {
				writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "个人简介最多填写 500 个字符")
				return
			}
		}
		if input.LinkIcons != nil && (input.Links == nil || len(*input.Links) != len(*input.LinkIcons)) {
			writeError(c, 400, "VALIDATION_FAILED", "请为每条个人链接提供对应的图标")
			return
		}
		if input.Links != nil {
			for i, link := range *input.Links {
				link = strings.TrimSpace(link)
				parsed, err := url.Parse(link)
				if len(link) > 512 || err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil {
					writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "个人链接必须是有效的 HTTP 或 HTTPS 地址，每条最多 512 字节")
					return
				}
				(*input.Links)[i] = link
			}
		}
		changes := system.ProfileChanges{
			DisplayName: input.DisplayName, Bio: input.Bio, Links: input.Links, LinkIcons: input.LinkIcons,
			Email: input.Email, EmailCode: input.EmailCode, CurrentPassword: input.CurrentPassword, Birthday: input.Birthday, PhoneCode: input.PhoneCode, PhoneNumber: input.PhoneNumber, Location: input.Location,
		}
		profile, err := users.UpdateOwnProfile(c.Request.Context(), user, c.Writer.Header().Get("X-Request-ID"), changes)
		switch {
		case errors.Is(err, auth.ErrSession):
			unauthorized(c)
		case errors.Is(err, auth.ErrCredentials):
			writeError(c, 400, "PASSWORD_INVALID", "请输入正确的当前密码")
		case emailError(c, err):
			return
		case errors.Is(err, system.ErrProfileIcon):
			writeError(c, 400, "PROFILE_ICON_INVALID", "图标无效，请重新选择或上传图片")
		case errors.Is(err, system.ErrProfileRequired):
			writeError(c, 400, "PROFILE_REQUIRED", "显示名称和电子邮箱不能为空")
		case errors.Is(err, system.ErrProfileLocation):
			writeError(c, http.StatusBadRequest, "PROFILE_LOCATION_INVALID", "请选择已启用的区县或县级市")
		case err != nil:
			unavailable(c)
		default:
			c.JSON(http.StatusOK, gin.H{"data": profile})
		}
	}))
	// @Summary 获取当前账号权限
	// @Param watch query string false "上一份权限的 revision，最多等待 8 秒，不延长空闲会话"
	// @Success 204 "权限没有变化"
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Produce json
	// @Success 200 {object} swaggerData{data=accountAccess} "操作成功"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/me/permissions [get]
	api.GET("/me/permissions", protect(service, func(c *gin.Context, user auth.Account, _ string) {
		readAccess(c, service, settings, user)
	}))
	// @Summary 退出当前会话
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Success 204 "操作成功"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/auth/logout [post]
	api.POST("/auth/logout", protect(service, func(c *gin.Context, _ auth.Account, sid string) {
		if err := service.Logout(c.Request.Context(), sid); err != nil {
			unavailable(c)
			return
		}
		c.Status(http.StatusNoContent)
	}))
	// @Summary 修改当前账号密码
	// @Tags 认证与会话
	// @Security BearerAuth
	// @Accept json
	// @Param body body changePasswordRequest true "请求数据"
	// @Success 204 "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "认证失败或会话过期"
	// @Failure 403 {object} apiErrorResponse "权限不足或请求来源不受信任"
	// @Failure 413 {object} apiErrorResponse "请求体超出限制"
	// @Failure 415 {object} apiErrorResponse "请求必须使用 JSON"
	// @Failure 503 {object} apiErrorResponse "服务暂不可用"
	// @Router /api/v1/me/password [post]
	api.POST("/me/password", protectWrite(service, system.PasswordUpdate, "USER", func(c *gin.Context, user auth.Account, _ string) {
		var input changePasswordRequest
		if !bindJSON(c, origin, &input) {
			return
		}
		if !user.EmailVerified || user.Email == "" {
			writeError(c, 400, "EMAIL_REQUIRED", "请先在个人资料中绑定并验证邮箱。")
			return
		}
		err := users.ChangePassword(c.Request.Context(), user, c.Writer.Header().Get("X-Request-ID"), input.Current, input.Next, input.EmailCode)
		if err != nil && emailError(c, err) {
			return
		}
		switch {
		case errors.Is(err, auth.ErrCredentials):
			writeError(c, http.StatusBadRequest, "INVALID_CURRENT_PASSWORD", "当前密码错误")
		case errors.Is(err, auth.ErrSession):
			unauthorized(c)
		case err != nil:
			unavailable(c)
		default:
			if err := users.NotifyPassword(c.Request.Context(), user.ID); err != nil {
				c.Set("login_message_failed", true)
			}
			c.Status(http.StatusNoContent)
		}
	}))
}

func readAccess(c *gin.Context, service *auth.Service, settings system.SettingsService, user auth.Account) {
	ctx := c.Request.Context()
	watch := c.Query("watch")
	timer := time.NewTimer(8 * time.Second)
	defer timer.Stop()
	for {
		// Subscribe before opening the snapshot so a concurrent commit cannot be lost.
		changed := service.AccessEvents.Next()
		access, err := service.Access(ctx, user)
		if errors.Is(err, auth.ErrSession) {
			unauthorized(c)
			return
		}
		if err != nil {
			unavailable(c)
			return
		}
		// The homepage switch changes route availability without changing RBAC.
		homeEnabled := false
		if access.IsSuperAdmin {
			home := settings.HomeTheme(ctx)
			homeEnabled = home != nil && home.Enabled
		}
		data, err := json.Marshal(struct {
			auth.Access
			HomeEnabled bool
		}{access, homeEnabled})
		if err != nil {
			unavailable(c)
			return
		}
		hash := sha256.Sum256(data)
		revision := hex.EncodeToString(hash[:])
		if watch != revision {
			ui := settings.UISettings(ctx)
			ui.HomeEnabled = homeEnabled
			c.JSON(http.StatusOK, gin.H{"data": accountAccess{Access: access, Revision: revision, UISettings: ui}})
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			c.Status(http.StatusNoContent)
			return
		case <-changed:
			// No open database transaction or connection while waiting. Check
			// logout and expiration again before returning any changed data.
			if _, _, err := service.ObserveSession(ctx, strings.Fields(c.GetHeader("Authorization"))[1]); err != nil {
				if errors.Is(err, auth.ErrSession) {
					unauthorized(c)
				} else {
					unavailable(c)
				}
				return
			}
		}
	}
}

func protect(service *auth.Service, handler func(*gin.Context, auth.Account, string)) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		c.Header("Cache-Control", "no-store")
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			unauthorized(c)
			return
		}
		authenticate := service.Authenticate
		if c.FullPath() == "/api/v1/me/permissions" && c.Query("watch") != "" {
			authenticate = service.ObserveSession
		}
		user, sid, err := authenticate(auth.WithDevice(ctx, c.Request.UserAgent(), normalizeLoginIP(c.ClientIP())), parts[1])
		if errors.Is(err, auth.ErrSession) {
			unauthorized(c)
			return
		}
		if err != nil {
			unavailable(c)
			return
		}
		if value, ok := c.Get(apiLimiterContextKey); ok {
			limiter := value.(auth.APILimiter)
			start := time.Now()
			wait, limitErr := limiter.CheckUserRoute(ctx, user.ID, c.Request.Method, c.FullPath())
			requestlog.Record(ctx, requestlog.UserLimit, start)
			if apiLimitDenied(c, wait, limitErr) {
				return
			}
		}
		defer requestlog.Record(ctx, requestlog.Handler, time.Now())
		handler(c, user, sid)
	}
}

func bindJSON(c *gin.Context, origin string, target any) bool {
	return bindJSONLimit(c, origin, target, 8*1024)
}

const (
	maxAssignmentBody = 256 * 1024
	maxAssignmentIDs  = 10_000
)

func bindJSONLimit(c *gin.Context, origin string, target any, limit int64) bool {
	if incoming := c.GetHeader("Origin"); incoming != "" && !sameOrigin(incoming, origin) {
		writeError(c, http.StatusForbidden, "ORIGIN_DENIED", "请求来源不受信任")
		return false
	}
	if c.ContentType() != "application/json" {
		writeError(c, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "请求必须使用 JSON")
		return false
	}
	if c.Request.ContentLength > limit {
		writeError(c, http.StatusRequestEntityTooLarge, "REQUEST_TOO_LARGE", "请求内容超过大小限制")
		return false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	if err := c.ShouldBindJSON(target); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(c, http.StatusRequestEntityTooLarge, "REQUEST_TOO_LARGE", "请求内容超过大小限制")
			return false
		}
		writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", "请求字段不符合要求")
		return false
	}
	return true
}

func parseAssignmentIDs(c *gin.Context, values []string, invalid func(*gin.Context)) ([]int64, bool) {
	if len(values) > maxAssignmentIDs {
		writeError(c, http.StatusBadRequest, "TOO_MANY_ASSIGNMENTS", "单次授权最多提交 10000 个选项")
		return nil, false
	}
	ids, ok := parseDistinctIDs(values)
	if !ok {
		invalid(c)
	}
	return ids, ok
}

func sameOrigin(incoming, expected string) bool {
	parsed, err := url.Parse(incoming)
	return err == nil && parsed.Path == "" && strings.EqualFold(incoming, expected)
}

func parseDistinctIDs(values []string) ([]int64, bool) {
	ids := make([]int64, 0, len(values))
	seen := make(map[int64]bool, len(values))
	for _, value := range values {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id < 1 || seen[id] {
			return nil, false
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids, true
}

func unauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", "Bearer")
	writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "请重新登录")
}

func unavailable(c *gin.Context) {
	writeError(c, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "服务暂不可用")
}

func writeError(c *gin.Context, status int, code, message string) {
	c.Set(operationErrorCodeKey, code)
	c.JSON(status, apiErrorResponse{Error: apiError{Code: code, Message: message}, RequestID: c.Writer.Header().Get("X-Request-ID")})
}
