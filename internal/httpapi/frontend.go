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
)

func registerFrontend(router *gin.Engine, files fs.FS) error {
	index, err := fs.ReadFile(files, "index.html")
	if err != nil {
		return fmt.Errorf("load frontend index: %w", err)
	}
	static := http.FileServerFS(files)
	router.NoRoute(func(c *gin.Context) {
		request := c.Request
		if request.Method != http.MethodGet && request.Method != http.MethodHead || reservedFrontendPath(request.URL.Path) {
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
				static.ServeHTTP(c.Writer, request)
				return
			case (err != nil && !errors.Is(err, fs.ErrNotExist)) || file == "assets" ||
				strings.HasPrefix(file, "assets/") || path.Ext(file) != "":
				http.NotFound(c.Writer, request)
				return
			}
		}
		c.Header("Cache-Control", "no-cache")
		c.Header("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-src 'self' https: http:; base-uri 'none'; object-src 'none'; frame-ancestors 'none'")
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
