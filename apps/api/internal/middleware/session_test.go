package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/synapse/api/internal/auth"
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
		clearCookie                 bool
	}{
		{"cookie only", "abc", "", "abc", true},
		{"bearer only", "", "abc", "abc", false},
		{"matching", "abc", "abc", "abc", true},
		{"newer cookie", "other", "abc", "abc", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			validator := &mockSessionValidator{}
			r := gin.New()
			r.POST("/auth/logout", LogoutSessionMiddleware(validator, "session"), func(c *gin.Context) {
				if c.GetBool("clear_session_cookie") != tc.clearCookie {
					t.Fatal("incorrect cookie clearing decision")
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
