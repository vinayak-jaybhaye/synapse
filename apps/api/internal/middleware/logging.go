package middleware

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// LoggingMiddleware records the matched route template. Raw paths and queries
// can contain credentials, invite codes, search terms and other private data.
func LoggingMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		method := c.Request.Method
		switch method {
		case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
			http.MethodPatch, http.MethodDelete, http.MethodOptions, http.MethodConnect, http.MethodTrace:
		default:
			method = "OTHER"
		}

		slog.Info("Request handled",
			"status", c.Writer.Status(),
			"method", method,
			"path", route,
			"ip", c.ClientIP(),
			"latency", time.Since(start),
		)
	}
}
