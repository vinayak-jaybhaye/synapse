package middleware

import (
	stderrors "errors"
	"log/slog"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/synapse/api/internal/auth"
	"github.com/synapse/api/internal/errors"
	"github.com/synapse/httpauth"
)

func SessionMiddleware(sessionSvc auth.SessionService, cookieName string) gin.HandlerFunc {
	return sessionMiddleware(sessionSvc, cookieName, false)
}

// LogoutSessionMiddleware lets a native or legacy client revoke its explicitly captured bearer
// session even if another tab has replaced the cookie in the meantime.
func LogoutSessionMiddleware(sessionSvc auth.SessionService, cookieName string) gin.HandlerFunc {
	return sessionMiddleware(sessionSvc, cookieName, true)
}

func sessionMiddleware(sessionSvc auth.SessionService, cookieName string, logout bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var tokenStr string

		// 1. Try to extract from cookie
		cookieVal, err := c.Cookie(cookieName)
		if err == nil && cookieVal != "" {
			tokenStr = cookieVal
		}

		// 2. Accept bearer-only requests, but reject conflicting credentials.
		// A different tab may have switched accounts and replaced the cookie.
		parts := strings.Fields(c.GetHeader("Authorization"))
		hasBearer := len(parts) == 2 && strings.EqualFold(parts[0], "Bearer")
		if hasBearer {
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
		c.Set("cookie_authenticated", !hasBearer)

		c.Next()
	}
}

// RequireSessionBinding prevents cross-site form submissions and stale browser
// tabs from acting with a different session's automatically attached cookie.
// A session ID is an identifier, not a credential; authentication has already
// verified the cookie or explicit bearer token.
func RequireSessionBinding(c *gin.Context) {
	requireSessionBinding(c, c.GetHeader(httpauth.SessionIDHeader))
}

// RequireAttachmentSessionBinding allows HTML media elements and downloads
// to supply the public session ID on this read-only route.
func RequireAttachmentSessionBinding(c *gin.Context) {
	expected := c.GetHeader(httpauth.SessionIDHeader)
	if expected == "" {
		expected = c.Query("session_id")
	}
	requireSessionBinding(c, expected)
}

func requireSessionBinding(c *gin.Context, expected string) {
	if expected == "" && c.GetBool("cookie_authenticated") {
		errors.HandleError(c, errors.NewForbidden("Session binding required"))
		c.Abort()
		return
	}
	if expected != "" && expected != strconv.FormatInt(c.GetInt64("session_id"), 10) {
		errors.HandleError(c, &errors.APIError{Status: 409, Code: "SESSION_MISMATCH", Message: "Browser session changed"})
		c.Abort()
		return
	}
	c.Next()
}
