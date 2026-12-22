package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"zelior/internal/auth"
	"zelior/internal/openplatform"
)

func TestAuthorizationPages(t *testing.T) {
	client := openplatform.Client{AppName: "Example <App>", ClientInput: openplatform.ClientInput{Name: "Desktop"}}
	user := auth.Account{Username: "demo", DisplayName: "示例用户"}
	for _, test := range []struct {
		name, scope  string
		login        bool
		want, absent []string
	}{
		{"login", "openid", true, []string{`name="username"`, `autocomplete="current-password"`, `value="login"`, `role="alert"`}, []string{"示例用户", "@demo", `value="allow"`}},
		{"identity", "openid", false, []string{"示例用户", "@demo", "验证账号身份", "http://127.0.0.1:51000", `value="allow"`, `value="deny"`}, []string{"读取个人资料", `type="password"`}},
		{"profile", "openid profile", false, []string{"验证账号身份", "读取个人资料", "用户名和显示名称"}, []string{`value="login"`}},
	} {
		t.Run(test.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			openPageHeaders(c)
			in := openplatform.AuthorizeInput{Scope: test.scope, RedirectURI: "http://127.0.0.1:51000/private-path"}
			renderOpenPage(c, http.StatusOK, "example-flow", in, client, user, "登录已过期", test.login)
			body := rec.Body.String()
			if rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
				t.Fatal("missing authorization headers")
			}
			for _, value := range append(test.want, "Example &lt;App&gt;", "Desktop", `method="post" action="/oauth/authorize"`, `name="flow" value="example-flow"`, "</html>") {
				if !strings.Contains(body, value) {
					t.Errorf("missing %q", value)
				}
			}
			for _, value := range append(test.absent, "<App>", "private-path", "<script") {
				if strings.Contains(body, value) {
					t.Errorf("unexpected %q", value)
				}
			}
		})
	}
}
