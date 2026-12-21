package handlers

import "github.com/gin-gonic/gin"

// NoStore returns a middleware that sets `Cache-Control: no-store` on
// every response, so that browsers and shared caches (e.g. a CDN in front
// of Terralist) do not store authenticated or session-dependent responses.
func NoStore() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "no-store")
		ctx.Next()
	}
}
