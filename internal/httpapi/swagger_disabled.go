//go:build !devdocs

package httpapi

import "github.com/gin-gonic/gin"

// The default release binary excludes the documentation handler and its assets.
func registerSwagger(*gin.Engine) {}
