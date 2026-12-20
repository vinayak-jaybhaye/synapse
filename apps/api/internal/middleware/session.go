package middleware

import (
	stderrors "errors"
	"log/slog"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/synapse/api/internal/auth"
	"github.com/synapse/api/internal/errors"
)

func SessionMiddleware(sessionSvc auth.SessionService, cookieName string) gin.HandlerFunc {
	return sessionMiddleware(sessionSvc, cookieName, false)
}

// LogoutSessionMiddleware lets a browser revoke its explicitly captured bearer
// session even if another tab has replaced the cookie in the meantime.
func LogoutSessionMiddleware(sessionSvc auth.SessionService, cookieName string) gin.HandlerFunc {
	return sessionMiddleware(sessionSvc, cookieName, true)
}

func sessionMiddleware(sessionSvc auth.SessionService, cookieName string, logout bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var tokenStr string

		// 1. Try to extract from cookie
		cookieVal, err := c.Cookie(cookieName)
		if err == nil && cookieVal != "" {
			tokenStr = cookieVal
		}

		// 2. Accept bearer-only requests, but reject conflicting credentials.
		// A different tab may have switched accounts and replaced the cookie.
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			if tokenStr != "" && tokenStr != parts[1] && !logout {
				errors.HandleError(c, errors.NewConflict("Session credentials do not match"))
				c.Abort()
				return
			}
			tokenStr = parts[1]
		}

		if tokenStr == "" {
			errors.HandleError(c, errors.NewUnauthorized("Authentication credentials missing"))
			c.Abort()
			return
		}

		session, err := sessionSvc.ValidateSessionToken(c.Request.Context(), tokenStr)
		if err != nil {
			var invalid *auth.InvalidSessionError
			if stderrors.As(err, &invalid) {
				errors.HandleError(c, errors.NewUnauthorized("Invalid or expired session"))
			} else {
				slog.Error("failed to validate session", "err", err)
				errors.HandleError(c, errors.NewInternal("Unable to verify session"))
			}
			c.Abort()
			return
		}

		// Inject details in context
		c.Set("user_id", session.UserID)
		c.Set("session_id", session.ID)
		c.Set("device_id", session.DeviceID)
		if logout {
			c.Set("clear_session_cookie", cookieVal != "" && cookieVal == tokenStr)
		}

		c.Next()
	}
}
