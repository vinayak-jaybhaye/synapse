package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/synapse/api/internal/config"
	"github.com/synapse/httpauth"
	"github.com/synapse/ratelimit"
)

type allowTestLimiter struct{}

func (allowTestLimiter) Allow(context.Context, string, string, ratelimit.Policy) (ratelimit.Decision, error) {
	return ratelimit.Decision{Allowed: true}, nil
}

type browserAuthService struct {
	SessionService
	called        bool
	replacedToken string
}

func (s *browserAuthService) response() (*AuthResponse, string, error) {
	s.called = true
	return &AuthResponse{Token: "fixture-token", SessionID: 123, User: UserDTO{ID: 7}}, "fixture-token", nil
}

func (s *browserAuthService) Login(_ context.Context, _ *LoginRequest, _, _, replacedToken string) (*AuthResponse, string, error) {
	s.replacedToken = replacedToken
	return s.response()
}

func (s *browserAuthService) Register(_ context.Context, _ *RegisterRequest, _, _, replacedToken string) (*AuthResponse, string, error) {
	s.replacedToken = replacedToken
	return s.response()
}

func TestBrowserAuthenticationDoesNotReturnBearerToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, route := range []struct {
		path       string
		wantStatus int
	}{
		{"/login", http.StatusOK},
		{"/register", http.StatusCreated},
	} {
		for _, tc := range []struct {
			name, origin, mode, contentType string
			wantStatus                      int
			wantToken                       bool
		}{
			{"browser cookie", "http://localhost:3000", httpauth.CookieMode, "application/json", route.wantStatus, false},
			{"browser missing mode", "http://localhost:3000", "", "application/json", http.StatusForbidden, false},
			{"cross-site form body", "", "", "text/plain", http.StatusUnsupportedMediaType, false},
			{"native bearer", "", "", "application/json", route.wantStatus, true},
		} {
			t.Run(route.path+"/"+tc.name, func(t *testing.T) {
				service := &browserAuthService{}
				h := NewAuthHandler(nil, service, &config.Config{SessionCookieName: "session_token", SessionCookieSecure: true, SessionTTL: time.Hour}, allowTestLimiter{})
				r := gin.New()
				r.POST("/login", h.Login)
				r.POST("/register", h.Register)
				req := httptest.NewRequest(http.MethodPost, route.path, strings.NewReader(`{"username":"example","email":"example@example.test","password":"fixture123","device_id":"test","platform":"web"}`))
				req.Header.Set("Content-Type", tc.contentType)
				req.AddCookie(&http.Cookie{Name: "session_token", Value: "previous-cookie"})
				if tc.origin != "" {
					req.Header.Set("Origin", tc.origin)
				}
				if tc.mode != "" {
					req.Header.Set(httpauth.SessionModeHeader, tc.mode)
				}
				res := httptest.NewRecorder()
				r.ServeHTTP(res, req)
				if res.Code != tc.wantStatus {
					t.Fatalf("status %d, want %d", res.Code, tc.wantStatus)
				}
				cookies := res.Result().Cookies()
				if tc.wantStatus >= 400 {
					if service.called || len(cookies) != 0 {
						t.Fatal("rejected authentication reached session creation")
					}
					return
				}
				var payload map[string]json.RawMessage
				if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil {
					t.Fatal(err)
				}
				if _, exists := payload["token"]; exists != tc.wantToken {
					t.Fatal("incorrect bearer token exposure")
				}
				if string(payload["session_id"]) != `"123"` {
					t.Fatal("missing public session ID")
				}
				if tc.wantToken {
					if len(cookies) != 0 || service.replacedToken != "" {
						t.Fatal("native authentication modified the browser cookie session")
					}
				} else if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure ||
					cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].Domain != "" || cookies[0].Path != "/" ||
					service.replacedToken != "previous-cookie" {
					t.Fatal("incorrect session cookie attributes or replacement credential")
				}
				if res.Header().Get("Cache-Control") != "no-store" {
					t.Fatal("authentication response can be cached")
				}
			})
		}
	}
}
