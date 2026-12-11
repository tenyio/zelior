package httpapi

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/openplatform"
)

func registerOpenProtocol(router *gin.Engine, h openProtocol) {
	router.GET("/.well-known/openid-configuration", func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.JSON(http.StatusOK, h.provider.Metadata())
	})
	router.GET("/oauth/jwks", func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Cache-Control", "public, max-age=60")
		c.JSON(http.StatusOK, h.provider.JWKS())
	})
	router.GET("/oauth/authorize", h.ingress, h.authorize)
	router.POST("/oauth/authorize", h.ingress, h.authorizeSubmit)
	router.POST("/oauth/token", h.ingress, h.cors(http.MethodPost), h.token)
	router.POST("/oauth/revoke", h.ingress, h.cors(http.MethodPost), h.revokeToken)
	router.GET("/oauth/userinfo", h.ingress, h.cors(http.MethodGet), h.userInfo)
	router.OPTIONS("/oauth/token", h.ingress, h.cors(http.MethodPost))
	router.OPTIONS("/oauth/revoke", h.ingress, h.cors(http.MethodPost))
	router.OPTIONS("/oauth/userinfo", h.ingress, h.cors(http.MethodGet))
}

func (h openProtocol) ingress(c *gin.Context) {
	wait, err := h.apiLimiter.CheckIP(c.Request.Context(), c.ClientIP())
	if openRateError(c, wait, err) {
		c.Abort()
	}
}

func (h openProtocol) limitClientSource(c *gin.Context, client string) bool {
	if len(client) == 0 || len(client) > 80 {
		protocolError(c, openplatform.InvalidClient)
		return false
	}
	wait, err := h.apiLimiter.CheckOpenClientSource(c.Request.Context(), client, c.FullPath(), c.ClientIP())
	return !openRateError(c, wait, err)
}

type openQuotaExceeded int

func (openQuotaExceeded) Error() string { return "open client quota exceeded" }

func openRateError(c *gin.Context, wait int, err error) bool {
	if err != nil {
		protocolError(c, err)
		return true
	}
	if wait == 0 {
		return false
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Retry-After", strconv.Itoa(wait))
	c.JSON(http.StatusTooManyRequests, gin.H{"error": "temporarily_unavailable"})
	return true
}

func (h openProtocol) cors(method string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Add("Vary", "Origin")
		origin := c.GetHeader("Origin")
		if origin == "" && c.Request.Method != http.MethodOptions {
			return
		}
		allowed, err := h.provider.AllowOrigin(c.Request.Context(), origin)
		if err != nil {
			protocolError(c, err)
			c.Abort()
			return
		}
		if !allowed {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "invalid_request"})
			return
		}
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Expose-Headers", "X-Request-ID, Retry-After, WWW-Authenticate")
		if c.Request.Method == http.MethodOptions {
			if c.GetHeader("Access-Control-Request-Method") != method {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			c.Header("Access-Control-Allow-Methods", method)
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
			c.AbortWithStatus(http.StatusNoContent)
		}
	}
}

func (h openProtocol) token(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	form, ok := openForm(c)
	if !ok {
		return
	}
	in, err := tokenInput(c, form)
	if err != nil {
		protocolError(c, err)
		return
	}
	if !h.limitClientSource(c, in.ClientID) {
		return
	}
	result, err := h.provider.Token(c.Request.Context(), in, c.GetHeader("Origin"), c.Writer.Header().Get("X-Request-ID"),
		func(ctx context.Context, clientID string) error {
			wait, err := h.apiLimiter.CheckOpenClient(ctx, clientID, c.FullPath())
			if err == nil && wait > 0 {
				return openQuotaExceeded(wait)
			}
			return err
		})
	if err != nil {
		var limit openQuotaExceeded
		if errors.As(err, &limit) {
			openRateError(c, int(limit), nil)
			return
		}
		protocolError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h openProtocol) revokeToken(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, ok := openForm(c)
	if !ok {
		return
	}
	in, err := tokenInput(c, form)
	if err != nil {
		protocolError(c, err)
		return
	}
	if form.Get("token") == "" {
		protocolError(c, openplatform.InvalidRequest)
		return
	}
	if !h.limitClientSource(c, in.ClientID) {
		return
	}
	if err := h.provider.Revoke(c.Request.Context(), in, c.GetHeader("Origin"), form.Get("token"), c.Writer.Header().Get("X-Request-ID")); err != nil {
		protocolError(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func (h openProtocol) userInfo(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	info, err := h.provider.UserInfo(c.Request.Context(), openBearer(c), c.GetHeader("Origin"))
	if err != nil {
		protocolError(c, err)
		return
	}
	c.JSON(http.StatusOK, info)
}

func openBearer(c *gin.Context) string {
	parts := strings.Fields(c.GetHeader("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return parts[1]
}

func openForm(c *gin.Context) (url.Values, bool) {
	media, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if media != "application/x-www-form-urlencoded" || c.Request.URL.RawQuery != "" {
		protocolError(c, openplatform.InvalidRequest)
		return nil, false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	if err := c.Request.ParseForm(); err != nil || !uniqueForm(c.Request.PostForm) {
		protocolError(c, openplatform.InvalidRequest)
		return nil, false
	}
	return c.Request.PostForm, true
}

func uniqueForm(values url.Values) bool {
	for _, value := range values {
		if len(value) != 1 {
			return false
		}
	}
	return true
}

func tokenInput(c *gin.Context, form url.Values) (openplatform.TokenInput, error) {
	in := openplatform.TokenInput{ClientID: form.Get("client_id"), GrantType: form.Get("grant_type"), Code: form.Get("code"),
		RedirectURI: form.Get("redirect_uri"), Verifier: form.Get("code_verifier"), RefreshToken: form.Get("refresh_token")}
	if form.Has("client_secret") || form.Has("client_assertion") || form.Has("scope") {
		return in, openplatform.InvalidRequest
	}
	if c.GetHeader("Authorization") == "" {
		return in, nil
	}
	client, secret, ok := c.Request.BasicAuth()
	if !ok {
		return in, openplatform.InvalidClient
	}
	client, err := url.QueryUnescape(client)
	if err != nil || (in.ClientID != "" && in.ClientID != client) {
		return in, openplatform.InvalidClient
	}
	secret, err = url.QueryUnescape(secret)
	if err != nil {
		return in, openplatform.InvalidClient
	}
	in.Basic, in.ClientID, in.Secret = true, client, secret
	return in, nil
}

func protocolError(c *gin.Context, err error) {
	var code openplatform.ProtocolError
	status := http.StatusBadRequest
	if errors.Is(err, auth.ErrSession) {
		code = openplatform.InvalidRequest
	} else if !errors.As(err, &code) {
		status, code = http.StatusServiceUnavailable, "temporarily_unavailable"
	}
	if code == openplatform.InvalidClient && strings.HasPrefix(strings.ToLower(c.GetHeader("Authorization")), "basic ") {
		c.Header("WWW-Authenticate", `Basic realm="zelior"`)
		status = http.StatusUnauthorized
	}
	if code == openplatform.InvalidToken {
		c.Header("WWW-Authenticate", `Bearer error="invalid_token"`)
		status = http.StatusUnauthorized
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(status, gin.H{"error": code})
}
