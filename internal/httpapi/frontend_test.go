package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestFrontendUsesSamePortAsAPI(t *testing.T) {
	const index = `<!doctype html><div id="root"></div>`
	files := fstest.MapFS{
		"index.html":         {Data: []byte(index)},
		"assets/app-hash.js": {Data: []byte("console.log('zelior')")},
		".env":               {Data: []byte("private")},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	router, err := NewRouter(log, RouterOptions{
		CheckReady: func(context.Context) error { return nil }, Frontend: files,
	}, Services{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		method, path string
		status       int
		body         string
	}{
		{http.MethodGet, "/", 200, index},
		{http.MethodGet, "/workspace", 200, index},
		{http.MethodGet, "/dict-types?code=sex", 200, index},
		{http.MethodHead, "/menus", 200, ""},
		{http.MethodGet, "/assets/app-hash.js", 200, "console.log('zelior')"},
		{http.MethodGet, "/assets/missing.js", 404, "404 page not found"},
		{http.MethodGet, "/assets/", 404, "404 page not found"},
		{http.MethodGet, "/.env", 404, "404 page not found"},
		{http.MethodGet, "/api/v1/me", 401, "UNAUTHORIZED"},
		{http.MethodGet, "/api/v1/missing", 404, "404 page not found"},
		{http.MethodGet, "/health/ready", 200, `"status":"ok"`},
		{http.MethodGet, "/swagger", 404, "404 page not found"},
		{http.MethodGet, "/swagger/index.html", 404, "404 page not found"},
		{http.MethodGet, "/swagger/doc.json", 404, "404 page not found"},
		{http.MethodPost, "/workspace", 404, "404 page not found"},
	} {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(tt.method, tt.path, nil))
			body := response.Body.String()
			if response.Code != tt.status || (tt.body == "" && body != "") || !strings.Contains(body, tt.body) {
				t.Fatalf("got HTTP %d with body %q, want %d containing %q", response.Code, body, tt.status, tt.body)
			}
			if strings.Contains(body, index) {
				if !strings.HasPrefix(response.Header().Get("Content-Type"), "text/html") || response.Header().Get("Cache-Control") != "no-cache" {
					t.Fatal("expected a revalidated HTML entry point")
				}
			}
		})
	}
}
