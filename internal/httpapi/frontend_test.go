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
		"index.html":          {Data: []byte(index)},
		"home-extension.html": {Data: []byte("<!doctype html>")},
		"assets/app-hash.js":  {Data: []byte("console.log('zelior')")},
		".env":                {Data: []byte("private")},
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
		{http.MethodGet, "/console", 200, index},
		{http.MethodGet, "/console/system-settings?channel=email", 200, index},
		{http.MethodGet, "/uc/messages?filter=unread", 200, index},
		{http.MethodGet, "/uc", 200, index},
		{http.MethodGet, "/console/parameters", 200, index},
		{http.MethodGet, "/console/dict-types?code=sex", 200, index},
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
		{http.MethodPost, "/console", 404, "404 page not found"},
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

	t.Run("isolated home extensions", func(t *testing.T) {
		for _, page := range []string{"/", "/uc", "/home-extension.html"} {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, page, nil))
			csp := response.Header().Get("Content-Security-Policy")
			if page == "/home-extension.html" {
				if response.Code != 200 || !strings.Contains(csp, "sandbox allow-scripts; frame-ancestors 'self'") || !strings.Contains(csp, "default-src 'none'") {
					t.Fatalf("missing extension isolation: %q", csp)
				}
			} else if !strings.Contains(csp, "frame-ancestors 'none'") || strings.Contains(csp, "script-src 'unsafe-inline'") {
				t.Fatalf("unexpected page policy: %q", csp)
			}
		}
	})
	t.Run("refresh after frontend rebuild", func(t *testing.T) {
		delete(files, "index.html")
		unavailable := httptest.NewRecorder()
		router.ServeHTTP(unavailable, httptest.NewRequest(http.MethodGet, "/", nil))
		if unavailable.Code != http.StatusServiceUnavailable || unavailable.Header().Get("Retry-After") != "1" {
			t.Fatalf("expected retryable response during rebuild, got HTTP %d", unavailable.Code)
		}
		const updated = `<script type="module" src="/assets/new.js"></script>`
		files["index.html"] = &fstest.MapFile{Data: []byte(updated)}
		delete(files, "assets/app-hash.js")
		files["assets/new.js"] = &fstest.MapFile{Data: []byte("export {}")}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/uc/devices", nil))
		if response.Code != http.StatusOK || response.Body.String() != updated {
			t.Fatalf("expected rebuilt entry point, got HTTP %d: %s", response.Code, response.Body)
		}
	})
}
