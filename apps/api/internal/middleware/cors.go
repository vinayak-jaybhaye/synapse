package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/synapse/httpauth"
)

// CORSMiddleware rejects untrusted origins before handlers can change state.
func CORSMiddleware(allowedOrigins map[string]bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Add("Vary", "Origin")
		origin := c.Request.Header.Get("Origin")
		if origin != "" {
			if origin == "null" || !allowedOrigins[origin] {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "untrusted origin"})
				return
			}
			c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
			c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
			c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, "+httpauth.SessionIDHeader+", "+httpauth.SessionModeHeader)
			c.Writer.Header().Set("Access-Control-Expose-Headers", "Retry-After")
			c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, HEAD, PUT, DELETE, PATCH")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
