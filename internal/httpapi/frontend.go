package httpapi

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"zelior/internal/system"
)

func registerFrontend(router *gin.Engine, files fs.FS, content system.Content) error {
	var static http.Handler
	if files != nil {
		if _, err := fs.ReadFile(files, "index.html"); err != nil {
			return fmt.Errorf("load frontend index: %w", err)
		}
		static = http.FileServerFS(files)
	}
	router.NoRoute(func(c *gin.Context) {
		request := c.Request
		if request.Method != http.MethodGet && request.Method != http.MethodHead || reservedFrontendPath(request.URL.Path) {
			http.NotFound(c.Writer, request)
			return
		}
		// Explicit API and protocol routes have already taken precedence. Only
		// look up valid public URLs, never open paths taken from the request.
		// Existing extensionless files can share an address with a new page.
		// HTML navigations get the SPA, subresources and explicit downloads get the file.
		shared := system.AccountPage(request.URL.Path)
		if shared {
			c.Writer.Header().Add("Vary", "Accept")
		}
		download := shared && c.Query("attachment") == "1"
		if content.DB != nil && (!shared || download || !strings.Contains(request.Header.Get("Accept"), "text/html")) {
			if public := system.ExistingAttachmentPath(request.URL.Path); public != "" && serveAttachment(c, content, public, !download) {
				return
			}
		}
		if files == nil {
			http.NotFound(c.Writer, request)
			return
		}
		name := strings.TrimPrefix(request.URL.Path, "/")
		if name != "" && name != "index.html" {
			file := strings.TrimSuffix(name, "/")
			if !fs.ValidPath(file) || strings.HasPrefix(file, ".") || strings.Contains(file, "/.") {
				http.NotFound(c.Writer, request)
				return
			}
			info, err := fs.Stat(files, file)
			switch {
			case err == nil && info.Mode().IsRegular() && name == file:
				if name == "home-extension.html" {
					// Only this static document can be framed by our own site. Its
					// opaque origin cannot access the host DOM or credentials.
					c.Header("Content-Security-Policy", "sandbox allow-scripts; frame-ancestors 'self'; default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'")
					c.Header("Cache-Control", "no-cache")
					c.Header("Referrer-Policy", "no-referrer")
				}
				static.ServeHTTP(c.Writer, request)
				return
			case (err != nil && !errors.Is(err, fs.ErrNotExist)) || file == "assets" ||
				strings.HasPrefix(file, "assets/") || path.Ext(file) != "":
				http.NotFound(c.Writer, request)
				return
			}
		}
		c.Header("Cache-Control", "no-cache")
		// A rebuild can replace the hashed assets while the server is running.
		index, err := fs.ReadFile(files, "index.html")
		if err != nil {
			c.Header("Retry-After", "1")
			http.Error(c.Writer, "Frontend temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		c.Header("Content-Security-Policy", "default-src 'self'; img-src 'self' https: http: data: blob:; style-src 'self' 'unsafe-inline'; frame-src 'self' https: http:; base-uri 'none'; object-src 'none'; frame-ancestors 'none'")
		http.ServeContent(c.Writer, request, "index.html", time.Time{}, bytes.NewReader(index))
	})
	return nil
}

func reservedFrontendPath(requestPath string) bool {
	namespace, _, _ := strings.Cut(strings.TrimPrefix(path.Clean(requestPath), "/"), "/")
	switch namespace {
	case "api", "health", "swagger", "oauth", "open", ".well-known":
		return true
	default:
		return false
	}
}
