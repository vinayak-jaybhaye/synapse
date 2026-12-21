package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/synapse/api/internal/config"
)

func TestLogoutRevokesAuthenticatedSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newMockSessionRepo()
	cfg := &config.Config{SessionCookieName: "test_session", SessionCookieSecure: true}
	svc := NewSessionService(repo, nil, cfg)
	ctx := context.Background()
	device := &Device{UserID: 1, DeviceID: "fixture", Platform: "web"}
	if err := repo.UpsertDevice(ctx, device); err != nil {
		t.Fatal(err)
	}
	hash := svc.(*sessionService).hashToken
	first := &Session{UserID: 1, DeviceID: device.ID, TokenHash: hash("current"), ExpiresAt: time.Now().Add(time.Hour)}
	other := &Session{UserID: 1, DeviceID: device.ID, TokenHash: hash("other"), ExpiresAt: time.Now().Add(time.Hour)}
	for _, session := range []*Session{first, other} {
		if err := repo.CreateSession(ctx, session, ""); err != nil {
			t.Fatal(err)
		}
	}
	handler := NewAuthHandler(nil, svc, cfg, allowTestLimiter{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	c.Set("user_id", int64(1))
	c.Set("session_id", first.ID)
	handler.Logout(c)
	if response.Code != http.StatusOK {
		t.Fatalf("logout status %d: %s", response.Code, response.Body.String())
	}
	if _, err := svc.ValidateSessionToken(ctx, "current"); err == nil {
		t.Fatal("revoked session token still authenticated")
	}
	if _, err := svc.ValidateSessionToken(ctx, "other"); err != nil {
		t.Fatalf("another session was affected: %v", err)
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 0 {
		t.Fatal("logout changed the shared session cookie")
	}
}

type failedLogoutService struct {
	SessionService
	err error
}

func (s failedLogoutService) RevokeSession(context.Context, int64, int64) error {
	return s.err
}

func TestLogoutRevocationErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"database failure", errors.New("database unavailable"), http.StatusInternalServerError},
		{"already deleted", ErrSessionNotFound, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewAuthHandler(nil, failedLogoutService{err: tc.err}, &config.Config{SessionCookieName: "test_session"}, allowTestLimiter{})
			response := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(response)
			c.Request = httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
			c.Set("user_id", int64(1))
			c.Set("session_id", int64(2))
			h.Logout(c)
			if response.Code != tc.want {
				t.Fatalf("status %d, want %d", response.Code, tc.want)
			}
			if len(response.Result().Cookies()) != 0 {
				t.Fatal("logout response changed the shared session cookie")
			}
		})
	}
}

func TestBearerLogoutPreservesUnrelatedCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewAuthHandler(nil, failedLogoutService{}, &config.Config{SessionCookieName: "test_session"}, allowTestLimiter{})
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	c.Set("user_id", int64(1))
	c.Set("session_id", int64(2))
	h.Logout(c)
	if response.Code != http.StatusOK || len(response.Result().Cookies()) != 0 {
		t.Fatal("bearer logout cleared an unrelated or absent cookie")
	}
}
