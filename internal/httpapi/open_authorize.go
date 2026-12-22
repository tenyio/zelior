package httpapi

import (
	"context"
	"crypto/rand"
	_ "embed"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/openplatform"
	"zelior/internal/system"
)

const openSessionCookie = "zelior_open_session"
const openFlowCookie = "zelior_open_flow_"

type openProtocol struct {
	users        system.Users
	origin       string
	provider     *openplatform.Provider
	accounts     *auth.Service
	loginLimiter auth.LoginLimiter
	apiLimiter   auth.APILimiter
}

func (h openProtocol) authorize(c *gin.Context) {
	openPageHeaders(c)
	if c.Request.URL.RawQuery == "" {
		restartAuthorization(c)
		return
	}
	values, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil || len(c.Request.URL.RawQuery) > 8192 || !uniqueForm(values) ||
		values.Has("request") || values.Has("request_uri") || values.Has("max_age") ||
		(values.Has("response_mode") && values.Get("response_mode") != "query") {
		protocolError(c, openplatform.InvalidRequest)
		return
	}
	in := openplatform.AuthorizeInput{
		ClientID: values.Get("client_id"), RedirectURI: values.Get("redirect_uri"), ResponseType: values.Get("response_type"),
		Scope: values.Get("scope"), State: values.Get("state"), Nonce: values.Get("nonce"), Challenge: values.Get("code_challenge"),
		Method: values.Get("code_challenge_method"), Prompt: values.Get("prompt"),
	}
	if !h.limitClientSource(c, in.ClientID) {
		return
	}
	ctx := c.Request.Context()
	client, mayRedirect, err := h.provider.ValidateAuthorization(ctx, in)
	if err != nil {
		if mayRedirect {
			openRedirect(c, in, "error", err.Error())
		} else {
			protocolError(c, err)
		}
		return
	}
	browser, _ := c.Cookie(openSessionCookie)
	account, err := h.provider.BrowserAccount(ctx, browser)
	if err != nil && !errors.Is(err, auth.ErrSession) {
		protocolError(c, err)
		return
	}
	needsLogin := err != nil || in.Prompt == "login"
	if needsLogin && in.Prompt == "none" {
		openRedirect(c, in, "error", "login_required")
		return
	}
	if !needsLogin && in.Prompt != "consent" {
		consent, err := h.provider.HasConsent(ctx, account.ID, client, in.Scope)
		if err != nil {
			protocolError(c, err)
			return
		}
		if consent {
			h.complete(c, account, openplatform.Flow{Request: in, ClientVersion: client.Version}, openplatform.ReuseConsent)
			return
		}
		if in.Prompt == "none" {
			openRedirect(c, in, "error", "consent_required")
			return
		}
	}
	if needsLogin {
		browser = ""
	}
	h.prompt(c, in, client, browser, account, needsLogin)
}

func (h openProtocol) authorizeSubmit(c *gin.Context) {
	openPageHeaders(c)
	if origin := c.GetHeader("Origin"); origin != "" && origin != h.provider.Issuer {
		protocolError(c, openplatform.InvalidRequest)
		return
	}
	form, ok := openForm(c)
	if !ok {
		return
	}
	id := form.Get("flow")
	if len(id) != 26 {
		protocolError(c, openplatform.InvalidRequest)
		return
	}
	browserProof, _ := c.Cookie(openFlowCookie + id)
	ctx := c.Request.Context()
	flow, err := h.provider.ReadFlow(ctx, id, browserProof)
	if err != nil {
		if errors.Is(err, openplatform.InvalidRequest) {
			restartAuthorization(c)
		} else {
			protocolError(c, err)
		}
		return
	}
	client, _, err := h.provider.ValidateAuthorization(ctx, flow.Request)
	if err != nil || client.Version != flow.ClientVersion {
		if err == nil {
			err = openplatform.InvalidRequest
		}
		protocolError(c, err)
		return
	}
	if !h.limitClientSource(c, flow.Request.ClientID) {
		return
	}
	browser, _ := c.Cookie(openSessionCookie)
	if form.Get("action") == "login" {
		h.login(c, client, flow, id, browser, form)
		return
	}
	action := form.Get("action")
	if action != "allow" && action != "deny" {
		protocolError(c, openplatform.InvalidRequest)
		return
	}
	if !flow.CanConfirm(browser) {
		renderOpenPage(c, http.StatusUnauthorized, id, flow.Request, client, auth.Account{}, "请先登录再确认授权。", true)
		return
	}
	account, err := h.provider.BrowserAccount(ctx, browser)
	if err != nil {
		if errors.Is(err, auth.ErrSession) {
			renderOpenPage(c, http.StatusUnauthorized, id, flow.Request, client, auth.Account{}, "登录会话已过期，请重新登录。", true)
		} else {
			protocolError(c, err)
		}
		return
	}
	if err := h.provider.ConsumeFlow(ctx, id); err != nil {
		protocolError(c, err)
		return
	}
	h.setCookie(c, openFlowCookie+id, "", -time.Second)
	decision := openplatform.DenyConsent
	if action == "allow" {
		decision = openplatform.ApproveConsent
	}
	h.complete(c, account, flow, decision)
}

func (h openProtocol) login(c *gin.Context, client openplatform.Client, flow openplatform.Flow, id, browser string, form url.Values) {
	ctx := c.Request.Context()
	username, password := strings.TrimSpace(form.Get("username")), form.Get("password")
	if username == "" || !validLogFilter(username, 64) || password == "" || len(password) > 512 {
		renderOpenPage(c, http.StatusBadRequest, id, flow.Request, client, auth.Account{}, "请填写有效的账号和密码。", true)
		return
	}
	start := time.Now()
	reason := "SERVICE_UNAVAILABLE"
	event := system.LoginLog{Username: username, IPAddress: normalizeLoginIP(c.ClientIP()), Result: "FAILURE", Reason: &reason}
	defer func() { recordLoginAudit(c, h.users, event, start) }()
	key, wait, err := h.loginLimiter.Reserve(ctx, c.ClientIP(), username)
	if err != nil {
		protocolError(c, err)
		return
	}
	if wait > 0 {
		event.Result, reason = "RATE_LIMITED", "RATE_LIMITED"
		c.Header("Retry-After", strconv.Itoa(wait))
		renderOpenPage(c, http.StatusTooManyRequests, id, flow.Request, client, auth.Account{}, "尝试次数过多，请稍后再试。", true)
		return
	}
	account, result, err := h.accounts.CheckCredentials(ctx, username, password)
	if result.UserID != 0 {
		event.UserID = &result.UserID
	}
	if errors.Is(err, auth.ErrCredentials) {
		reason = result.Reason
		renderOpenPage(c, http.StatusUnauthorized, id, flow.Request, client, auth.Account{}, "账号或密码错误。", true)
		return
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	_ = h.loginLimiter.Release(cleanup, key)
	if err != nil {
		protocolError(c, err)
		return
	}
	session, err := h.provider.StartBrowser(ctx, account, browser)
	if err != nil {
		protocolError(c, err)
		return
	}
	rememberBrowser(c, "", h.origin)
	event.Result, event.Reason = "SUCCESS", nil
	h.setCookie(c, openSessionCookie, session, openplatform.BrowserLifetime)
	if err := h.provider.ConsumeFlow(ctx, id); err != nil {
		protocolError(c, err)
		return
	}
	h.setCookie(c, openFlowCookie+id, "", -time.Second)
	if flow.Request.Prompt != "consent" {
		consent, err := h.provider.HasConsent(ctx, account.ID, client, flow.Request.Scope)
		if err != nil {
			protocolError(c, err)
			return
		}
		if consent {
			h.complete(c, account, flow, openplatform.ReuseConsent)
			return
		}
	}
	h.prompt(c, flow.Request, client, session, account, false)
}

func (h openProtocol) prompt(c *gin.Context, in openplatform.AuthorizeInput, client openplatform.Client, session string, account auth.Account, login bool) {
	browserProof := rand.Text()
	id, err := h.provider.StartFlow(c.Request.Context(), in, client, browserProof, session)
	if err != nil {
		protocolError(c, err)
		return
	}
	h.setCookie(c, openFlowCookie+id, browserProof, openplatform.FlowLifetime)
	renderOpenPage(c, http.StatusOK, id, in, client, account, "", login)
}

func (h openProtocol) complete(c *gin.Context, account auth.Account, flow openplatform.Flow, decision openplatform.ConsentDecision) {
	code, err := h.provider.Complete(c.Request.Context(), openAudit(c, account), flow, decision)
	switch {
	case errors.Is(err, openplatform.ConsentRequired):
		openRedirect(c, flow.Request, "error", openplatform.ConsentRequired.Error())
	case err != nil:
		protocolError(c, err)
	case decision != openplatform.DenyConsent:
		openRedirect(c, flow.Request, "code", code)
	default:
		openRedirect(c, flow.Request, "error", "access_denied")
	}
}

func (h openProtocol) setCookie(c *gin.Context, name, value string, age time.Duration) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: name, Value: value, Path: "/oauth/authorize", HttpOnly: true,
		Secure: strings.HasPrefix(h.provider.Issuer, "https://"), SameSite: http.SameSiteLaxMode, MaxAge: int(age / time.Second),
	})
}

func openRedirect(c *gin.Context, in openplatform.AuthorizeInput, key, value string) {
	query := url.Values{"state": {in.State}, key: {value}}
	c.Header("Referrer-Policy", "no-referrer")
	// Only a validated redirect reaches this function. Registration rejects queries and fragments.
	c.Header("Location", in.RedirectURI+"?"+query.Encode())
	c.Status(http.StatusSeeOther)
}

func openPageHeaders(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	// Keep the issuer's Origin on same-origin HTML form submissions.
	c.Header("Referrer-Policy", "same-origin")
	c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self' http: https:; base-uri 'none'; frame-ancestors 'none'")
}

func restartAuthorization(c *gin.Context) {
	if !strings.Contains(c.GetHeader("Accept"), "text/html") {
		protocolError(c, openplatform.InvalidRequest)
		return
	}
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Status(http.StatusBadRequest)
	_ = openPage.Execute(c.Writer, openPageData{Message: "请返回发起登录的应用，重新点击「使用 Zelior 登录」。"})
}

//go:embed open_authorize.html
var openPageHTML string

var openPage = template.Must(template.New("authorize").Parse(openPageHTML))

type openPageData struct {
	Flow, App, Client, Destination, Message string
	Account, Username                       string
	Login                                   bool
	Scopes                                  []string
}

func renderOpenPage(c *gin.Context, status int, id string, in openplatform.AuthorizeInput, client openplatform.Client, account auth.Account, message string, login bool) {
	data := openPageData{
		Flow: id, App: client.AppName, Client: client.Name, Message: message,
		Login: login, Scopes: strings.Fields(in.Scope),
	}
	// Show only the validated origin. The form still posts to the issuer.
	if target, err := url.Parse(in.RedirectURI); err == nil {
		data.Destination = target.Scheme + "://" + target.Host
	}
	if !login {
		data.Account, data.Username = account.DisplayName, account.Username
	}
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Status(status)
	_ = openPage.Execute(c.Writer, data)
}
