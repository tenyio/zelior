//go:build !devdocs

package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSwaggerExcludedFromReleaseBuild(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	router, err := NewRouter(log, RouterOptions{SwaggerEnabled: true}, Services{})
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range router.Routes() {
		if strings.HasPrefix(route.Path, "/swagger") {
			t.Errorf("release build registered %s %s", route.Method, route.Path)
		}
	}
	for _, path := range []string{"/swagger", "/swagger/index.html", "/swagger/doc.json", "/swagger/swagger-ui-bundle.js"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusNotFound {
			t.Errorf("%s returned %d, want 404", path, response.Code)
		}
	}
}
