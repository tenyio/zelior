//go:build devdocs

package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSwaggerRouteCoverage(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	options := RouterOptions{CheckReady: func(context.Context) error { return nil }}
	makeRouter := func(enabled bool) *gin.Engine {
		t.Helper()
		options.SwaggerEnabled = enabled
		router, err := NewRouter(log, options, Services{})
		if err != nil {
			t.Fatal(err)
		}
		return router
	}
	get := func(handler http.Handler, path string, status int) *httptest.ResponseRecorder {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != status {
			t.Fatalf("%s returned %d, want %d", path, response.Code, status)
		}
		return response
	}
	router := makeRouter(false)
	for _, path := range []string{"/swagger/index.html", "/swagger/doc.json", "/swagger/swagger-ui-bundle.js"} {
		get(router, path, http.StatusNotFound)
	}
	enabled := makeRouter(true)
	get(enabled, "/swagger/index.html", http.StatusOK)
	if initializer := get(enabled, "/swagger/swagger-initializer.js", http.StatusOK).Body.String(); !strings.Contains(initializer, "validatorUrl: null") || !strings.Contains(initializer, "persistAuthorization: false") {
		t.Fatal("expected local validation settings and transient authorization")
	}
	get(enabled, "/swagger/swagger-ui-bundle.js", http.StatusOK)
	response := get(enabled, "/swagger/doc.json", http.StatusOK)
	var document struct {
		Swagger string `json:"swagger"`
		Paths   map[string]map[string]struct {
			Security []map[string][]string `json:"security"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &document); err != nil || document.Swagger != "2.0" {
		t.Fatalf("invalid Swagger 2.0 document: %v", err)
	}

	public := map[string]bool{
		"GET /files/{year}/{month}/{filename}": true, "GET /api/v1/public/files/{key}": true, "GET /api/v1/public/navigation": true,
		"POST /api/v1/auth/sms-recover": true, "POST /api/v1/auth/sms-code": true, "POST /api/v1/auth/sms-login": true, "POST /api/v1/auth/sms-register": true,
		"GET /api/v1/auth/email-options": true, "POST /api/v1/auth/email-code": true, "POST /api/v1/auth/register": true, "POST /api/v1/auth/recover": true,
		"GET /health/live": true, "GET /health/ready": true, "GET /api/v1/setup/status": true,
		"POST /api/v1/setup": true, "POST /api/v1/auth/login": true, "POST /api/v1/auth/activate": true,
	}
	pathParam := regexp.MustCompile(`:([a-zA-Z]\w*)`)
	for _, route := range router.Routes() {
		path := pathParam.ReplaceAllString(route.Path, "{${1}}")
		operations := document.Paths[path]
		method := strings.ToLower(route.Method)
		operation, found := operations[method]
		if !found {
			t.Errorf("Swagger is missing %s %s", route.Method, path)
			continue
		}
		if public[route.Method+" "+path] {
			if len(operation.Security) != 0 {
				t.Errorf("public route %s %s has a security requirement", route.Method, path)
			}
		} else if len(operation.Security) != 1 || operation.Security[0]["BearerAuth"] == nil {
			t.Errorf("protected route %s %s is missing its Bearer requirement", route.Method, path)
		}
		delete(operations, method)
	}
	for path, operations := range document.Paths {
		for method := range operations {
			t.Errorf("Swagger documents unregistered route %s %s", method, path)
		}
	}
}
