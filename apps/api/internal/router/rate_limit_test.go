package router

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/synapse/api/internal/auth"
	"github.com/synapse/api/internal/config"
	"github.com/synapse/ratelimit"
)

type deniedScope struct {
	scope   string
	subject string
}

func (l *deniedScope) Allow(_ context.Context, scope, subject string, _ ratelimit.Policy) (ratelimit.Decision, error) {
	if scope == l.scope {
		l.subject = subject
		return ratelimit.Decision{RetryAfter: time.Second}, nil
	}
	return ratelimit.Decision{Allowed: true}, nil
}

func TestSensitiveRoutesAreRateLimited(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct{ method, path, scope, subject string }{
		{"POST", "/auth/login", "login-ip", "192.0.2.1"},
		{"POST", "/auth/register", "register-ip", "192.0.2.1"},
		{"POST", "/channels/1/messages", "message-write", "42"},
		{"PATCH", "/channels/1/messages/2", "message-write", "42"},
		{"DELETE", "/channels/1/messages/2", "message-write", "42"},
		{"GET", "/channels/1/messages", "message-read", "42"},
		{"PUT", "/channels/1/messages/2/reactions/thumbs", "message-write", "42"},
		{"POST", "/channels/1/read", "read-marker", "42"},
		{"GET", "/invites/example", "invite", "42"},
		{"POST", "/invites/example/join", "invite", "42"},
		{"POST", "/guilds/1/invites", "invite", "42"},
		{"GET", "/users/search?q=a", "user-search", "42"},
		{"POST", "/channels/1/attachments/upload-url", "media-upload", "42"},
		{"POST", "/users/@me/avatars/upload-url", "media-upload", "42"},
		{"POST", "/guilds/1/banners/upload-url", "media-upload", "42"},
		{"POST", "/media/uploads/2/complete", "media-complete", "42"},
		{"DELETE", "/media/uploads/2", "media-complete", "42"},
		{"GET", "/channels/1/attachments/2", "attachment-download", "42"},
		{"PATCH", "/users/@me", "media-settings", "42"},
		{"PATCH", "/guilds/1", "media-settings", "42"},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			l := &deniedScope{scope: tc.scope}
			svc := &browserSessionService{active: map[string]*auth.Session{"fixture": {ID: 1, UserID: 42}}}
			cfg := &config.Config{SessionCookieName: "session", SessionTTL: time.Hour}
			r := gin.New()
			_ = r.SetTrustedProxies(nil)
			// Nil domain handlers deliberately panic if a protected route bypasses its limit.
			SetupRoutes(r, svc, cfg, l, auth.NewAuthHandler(nil, svc, cfg, l), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			var body io.Reader
			if tc.method != http.MethodGet && tc.method != http.MethodDelete {
				body = strings.NewReader("{}")
			}
			req := httptest.NewRequest(tc.method, "/api/v1"+tc.path, body)
			req.Header.Set("Authorization", "Bearer fixture")
			req.Header.Set("Content-Type", "application/json")
			req.RemoteAddr = "192.0.2.1:12345"
			res := httptest.NewRecorder()
			r.ServeHTTP(res, req)
			if res.Code != http.StatusTooManyRequests || l.subject != tc.subject {
				t.Fatalf("status %d, identity %q", res.Code, l.subject)
			}
		})
	}
}

func TestAccountLimitNormalizesEmail(t *testing.T) {
	gin.SetMode(gin.TestMode)
	l := &deniedScope{scope: "login-account"}
	svc := &browserSessionService{active: map[string]*auth.Session{}}
	cfg := &config.Config{SessionCookieName: "session", SessionTTL: time.Hour}
	r := gin.New()
	_ = r.SetTrustedProxies(nil)
	SetupRoutes(r, svc, cfg, l, auth.NewAuthHandler(nil, svc, cfg, l), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"EXAMPLE@example.test","password":"password123","device_id":"fixture","platform":"web"}`))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusTooManyRequests || l.subject != "example@example.test" || len(svc.active) != 0 {
		t.Fatalf("account limit failed: %d %q", res.Code, l.subject)
	}
}
