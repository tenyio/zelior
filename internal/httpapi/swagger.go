//go:build devdocs

package httpapi

import (
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	_ "zelior/docs/swagger" // Register the generated API specification.
)

// @title Zelior 管理 API
// @version 1.0
// @description 可先调用登录接口，然后在 Authorize 中输入 Bearer 加空格和登录返回的 token。
// @description 请求超限时返回 429 RATE_LIMITED，Retry-After 为等待秒数。
// @BasePath /
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description 格式为 Bearer <token>。
func registerSwagger(router *gin.Engine) {
	assets := *swaggerFiles.Handler
	ui := ginSwagger.WrapHandler(&assets, ginSwagger.DocExpansion("none"))
	router.GET("/swagger/*path", func(c *gin.Context) {
		c.Header("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; base-uri 'none'; object-src 'none'; frame-ancestors 'none'")
		c.Header("Cache-Control", "no-store")
		ui(c)
	})
}

// These envelopes let Swag associate the data field with each endpoint's response type.
type swaggerData struct {
	Data any `json:"data"`
}

type swaggerPage struct {
	Data     any   `json:"data"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}
