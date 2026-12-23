// Package apidocs serves the API contract and Swagger UI from the binary.
package apidocs

import (
	_ "embed"
	"net/http"

	"github.com/gin-gonic/gin"
	swaggerfiles "github.com/swaggo/files/v2"
)

//go:embed openapi.yaml
var spec []byte

//go:embed index.html
var index []byte

// Register adds /docs, /docs/openapi.yaml and the Swagger UI assets.
func Register(r *gin.Engine) {
	r.GET("/docs", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", index)
	})
	r.GET("/docs/openapi.yaml", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/yaml; charset=utf-8", spec)
	})
	assets := http.FS(swaggerfiles.FS)
	for _, name := range []string{"swagger-ui.css", "swagger-ui-bundle.js"} {
		r.GET("/docs/assets/"+name, func(c *gin.Context) {
			c.FileFromFS(name, assets)
		})
	}
}
