package router

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/synapse/api/internal/auth"
	"github.com/synapse/api/internal/config"
	"github.com/synapse/api/internal/middleware"
	"github.com/synapse/httpauth"
	"github.com/synapse/ratelimit"
)

type allowTestLimiter struct{}

func (allowTestLimiter) Allow(context.Context, string, string, ratelimit.Policy) (ratelimit.Decision, error) {
	return ratelimit.Decision{Allowed: true}, nil
}

const browserOrigin = "http://localhost:3000"

type browserSessionService struct {
	auth.SessionService
	next   int64
	active map[string]*auth.Session
}

func (s *browserSessionService) Login(_ context.Context, _ *auth.LoginRequest, _, _, replacedToken string) (*auth.AuthResponse, string, error) {
	delete(s.active, replacedToken)
	s.next++
	token := fmt.Sprintf("fixture-%d", s.next)
	userID := s.next + 11
	s.active[token] = &auth.Session{ID: s.next, UserID: userID}
	return &auth.AuthResponse{
		Token: token, SessionID: s.next, User: auth.UserDTO{ID: userID},
	}, token, nil
}

func (s *browserSessionService) ValidateSessionToken(_ context.Context, token string) (*auth.Session, error) {
	if session := s.active[token]; session != nil {
		return session, nil
	}
	return nil, &auth.InvalidSessionError{}
}

func (s *browserSessionService) RevokeSession(_ context.Context, userID, sessionID int64) error {
	for token, session := range s.active {
		if session.UserID == userID && session.ID == sessionID {
			delete(s.active, token)
			return nil
		}
	}
	return auth.ErrSessionNotFound
}

func (s *browserSessionService) LogoutAll(_ context.Context, userID int64) error {
	for token, session := range s.active {
		if session.UserID == userID {
			delete(s.active, token)
		}
	}
	return nil
}

func newBrowserCookieRouter() (*gin.Engine, *browserSessionService) {
	gin.SetMode(gin.TestMode)
	service := &browserSessionService{next: 10, active: make(map[string]*auth.Session)}
	cfg := &config.Config{SessionCookieName: "session_token", SessionTTL: time.Hour, AllowedOrigins: map[string]bool{browserOrigin: true}}
	r := gin.New()
	_ = r.SetTrustedProxies(nil)
	r.Use(middleware.CORSMiddleware(cfg.AllowedOrigins))
	// Register the actual routes. Only auth handlers are exercised.
	SetupRoutes(r, service, cfg, allowTestLimiter{}, auth.NewAuthHandler(nil, service, cfg, allowTestLimiter{}), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	return r, service
}

func browserLogin(t *testing.T, r *gin.Engine, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"example@example.test","password":"fixture","device_id":"fixture","platform":"web"}`))
	req.Header.Set("Origin", browserOrigin)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(httpauth.SessionModeHeader, httpauth.CookieMode)
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusOK || len(res.Result().Cookies()) != 1 {
		t.Fatalf("login failed: %d", res.Code)
	}
	return res
}

func browserLogout(r *gin.Engine, path string, cookies []*http.Cookie, sessionID string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/"+path, nil)
	req.Header.Set("Origin", browserOrigin)
	req.Header.Set(httpauth.SessionIDHeader, sessionID)
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	return res
}

func TestBrowserCookieRoutes(t *testing.T) {
	r, service := newBrowserCookieRouter()
	res := browserLogin(t, r, nil)
	var login struct {
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	cookies := res.Result().Cookies()
	if login.SessionID != "11" || len(cookies) != 1 {
		t.Fatal("missing session binding or cookie")
	}

	for _, tc := range []struct {
		name, method, path, origin, sessionID string
		status                                int
	}{
		{"discover", "GET", "/auth/session", browserOrigin, "", 200},
		{"unbound protected read", "GET", "/users/@me", browserOrigin, "", 403},
		{"stale attachment", "GET", "/channels/1/attachments/2?session_id=12", "", "", 409},
		{"stale logout", "POST", "/auth/logout", browserOrigin, "12", 409},
		{"cross-site logout", "POST", "/auth/logout", "https://evil.example", "11", 403},
		{"logout form", "POST", "/auth/logout", browserOrigin, "", 403},
		{"bound logout", "POST", "/auth/logout", browserOrigin, "11", 200},
		{"revoked cookie", "GET", "/auth/session", browserOrigin, "", 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/api/v1"+tc.path, nil)
			req.AddCookie(cookies[0])
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.sessionID != "" {
				req.Header.Set(httpauth.SessionIDHeader, tc.sessionID)
			}
			res := httptest.NewRecorder()
			r.ServeHTTP(res, req)
			if res.Code != tc.status {
				t.Fatalf("status %d, want %d", res.Code, tc.status)
			}
			if tc.name == "bound logout" {
				expired := res.Result().Cookies()
				if _, active := service.active[cookies[0].Value]; active || len(expired) != 0 {
					t.Fatal("logout must revoke its session without changing cookies")
				}
			}
		})
	}
}

func TestLateLogoutResponsePreservesNewLoginCookie(t *testing.T) {
	for _, path := range []string{"logout", "logout-all"} {
		t.Run(path, func(t *testing.T) {
			r, service := newBrowserCookieRouter()
			jar, err := cookiejar.New(nil)
			if err != nil {
				t.Fatal(err)
			}
			base, err := url.Parse("http://localhost:8080")
			if err != nil {
				t.Fatal(err)
			}
			jar.SetCookies(base, browserLogin(t, r, nil).Result().Cookies())
			oldCookies := jar.Cookies(base)
			oldLogout := browserLogout(r, path, oldCookies, "11")
			if oldLogout.Code != http.StatusOK {
				t.Fatalf("logout status %d", oldLogout.Code)
			}
			// The old logout completed server-side, but its response was
			// delayed until after the browser accepted a newer login.
			newCookies := browserLogin(t, r, oldCookies).Result().Cookies()
			jar.SetCookies(base, newCookies)
			jar.SetCookies(base, oldLogout.Result().Cookies())
			current := jar.Cookies(base)
			if len(current) != 1 || current[0].Value != newCookies[0].Value {
				t.Fatal("late logout changed the newer login cookie")
			}
			if _, active := service.active[newCookies[0].Value]; !active {
				t.Fatal("newer session was revoked")
			}
			if _, active := service.active[oldCookies[0].Value]; active {
				t.Fatal("old session was not revoked")
			}
		})
	}
}

func TestNewBrowserLoginRevokesReplacedCookieSession(t *testing.T) {
	r, service := newBrowserCookieRouter()
	oldCookies := browserLogin(t, r, nil).Result().Cookies()
	otherCookies := browserLogin(t, r, nil).Result().Cookies()
	newCookies := browserLogin(t, r, oldCookies).Result().Cookies()
	if _, active := service.active[oldCookies[0].Value]; active {
		t.Fatal("replaced browser session remains valid")
	}
	if _, active := service.active[otherCookies[0].Value]; !active {
		t.Fatal("unrelated session was revoked")
	}
	staleLogout := browserLogout(r, "logout", newCookies, "11")
	if staleLogout.Code != http.StatusConflict || len(staleLogout.Result().Cookies()) != 0 {
		t.Fatal("stale logout was allowed to change the new login")
	}
	if _, active := service.active[newCookies[0].Value]; !active {
		t.Fatal("stale logout revoked the newer session")
	}
}
