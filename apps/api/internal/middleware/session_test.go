package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/synapse/api/internal/auth"
	"github.com/synapse/httpauth"
)

type mockSessionValidator struct {
	auth.SessionService
	token string
	err   error
}

func (s *mockSessionValidator) ValidateSessionToken(_ context.Context, token string) (*auth.Session, error) {
	s.token = token
	if s.err != nil {
		return nil, s.err
	}
	return &auth.Session{ID: 11, UserID: 22, DeviceID: 33}, nil
}

func TestSessionMiddlewareCredentialBinding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, cookie, bearer, token string
		err                         error
		status                      int
	}{
		{"cookie", "abc", "", "abc", nil, http.StatusNoContent},
		{"bearer", "", "abc", "abc", nil, http.StatusNoContent},
		{"matching credentials", "abc", "abc", "abc", nil, http.StatusNoContent},
		{"conflicting credentials", "other", "abc", "", nil, http.StatusConflict},
		{"invalid", "", "abc", "abc", &auth.InvalidSessionError{}, http.StatusUnauthorized},
		{"database error", "", "abc", "abc", errors.New("database unavailable"), http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			validator := &mockSessionValidator{err: tc.err}
			r := gin.New()
			r.Use(SessionMiddleware(validator, "session"))
			r.GET("/", func(c *gin.Context) {
				if c.GetInt64("user_id") != 22 || c.GetInt64("session_id") != 11 {
					t.Fatal("authenticated context was incorrect")
				}
				c.Status(http.StatusNoContent)
			})
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.cookie != "" {
				request.AddCookie(&http.Cookie{Name: "session", Value: tc.cookie})
			}
			if tc.bearer != "" {
				request.Header.Set("Authorization", "Bearer "+tc.bearer)
			}
			response := httptest.NewRecorder()
			r.ServeHTTP(response, request)
			if response.Code != tc.status || validator.token != tc.token {
				t.Fatalf("status %d token %q, want status %d token %q", response.Code, validator.token, tc.status, tc.token)
			}
		})
	}
}

func TestLogoutSessionMiddlewareCredentialBinding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, cookie, bearer, token string
		cookieAuthenticated         bool
	}{
		{"cookie only", "abc", "", "abc", true},
		{"bearer only", "", "abc", "abc", false},
		{"matching", "abc", "abc", "abc", false},
		{"newer cookie", "other", "abc", "abc", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			validator := &mockSessionValidator{}
			r := gin.New()
			r.POST("/auth/logout", LogoutSessionMiddleware(validator, "session"), func(c *gin.Context) {
				if c.GetBool("cookie_authenticated") != tc.cookieAuthenticated {
					t.Fatal("incorrect cookie authentication status")
				}
				c.Status(http.StatusNoContent)
			})
			request := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
			if tc.cookie != "" {
				request.AddCookie(&http.Cookie{Name: "session", Value: tc.cookie})
			}
			if tc.bearer != "" {
				request.Header.Set("Authorization", "Bearer "+tc.bearer)
			}
			response := httptest.NewRecorder()
			r.ServeHTTP(response, request)
			if response.Code != http.StatusNoContent || validator.token != tc.token {
				t.Fatalf("logout status %d token %q", response.Code, validator.token)
			}
		})
	}
}

func TestBrowserSessionBinding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, method, path, cookie, bearer, sessionID string
		status                                        int
	}{
		{"bound cookie mutation", "POST", "/write", "abc", "", "11", 204},
		{"missing CSRF header", "POST", "/write", "abc", "", "", 403},
		{"query cannot authorize mutation", "POST", "/write?session_id=11", "abc", "", "", 403},
		{"stale tab mutation", "POST", "/write", "abc", "", "12", 409},
		{"stale tab read", "GET", "/read", "abc", "", "12", 409},
		{"unbound browser read", "GET", "/read", "abc", "", "", 403},
		{"native bearer", "POST", "/write", "", "abc", "", 204},
		{"ID without credential", "POST", "/write", "", "", "11", 401},
		{"stale tab logout", "POST", "/logout", "abc", "", "12", 409},
		{"cookie logout", "POST", "/logout", "abc", "", "11", 204},
		{"attachment bound by public ID", "GET", "/attachment?session_id=11", "abc", "", "", 204},
		{"stale attachment", "GET", "/attachment?session_id=12", "abc", "", "", 409},
		{"attachment query is not authentication", "GET", "/attachment?session_id=11", "", "", "", 401},
		{"cookie identity discovery", "GET", "/session", "abc", "", "", 204},
	} {
		t.Run(tc.name, func(t *testing.T) {
			validator := &mockSessionValidator{}
			r := gin.New()
			handler := func(c *gin.Context) { c.Status(204) }
			r.POST("/write", SessionMiddleware(validator, "session"), RequireSessionBinding, handler)
			r.GET("/read", SessionMiddleware(validator, "session"), RequireSessionBinding, handler)
			r.POST("/logout", LogoutSessionMiddleware(validator, "session"), RequireSessionBinding, handler)
			r.GET("/attachment", SessionMiddleware(validator, "session"), RequireAttachmentSessionBinding, handler)
			r.GET("/session", SessionMiddleware(validator, "session"), handler)
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: "session", Value: tc.cookie})
			}
			if tc.bearer != "" {
				req.Header.Set("Authorization", "Bearer "+tc.bearer)
			}
			if tc.sessionID != "" {
				req.Header.Set(httpauth.SessionIDHeader, tc.sessionID)
			}
			res := httptest.NewRecorder()
			r.ServeHTTP(res, req)
			if res.Code != tc.status {
				t.Fatalf("status %d, want %d, body %s", res.Code, tc.status, res.Body.String())
			}
			if res.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("protected response is cacheable")
			}
		})
	}
}
