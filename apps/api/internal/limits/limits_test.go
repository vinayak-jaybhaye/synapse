package limits

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/synapse/ratelimit"
)

type fakeLimiter struct {
	decision       ratelimit.Decision
	err            error
	scope, subject string
}

func (l *fakeLimiter) Allow(_ context.Context, scope, subject string, _ ratelimit.Policy) (ratelimit.Decision, error) {
	l.scope, l.subject = scope, subject
	return l.decision, l.err
}

func TestBodyLimitRejectsBeforeHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, body string
		chunked    bool
		status     int
	}{
		{"at boundary", "12345678", false, 200}, {"known length", "123456789", false, 413}, {"chunked length", "123456789", true, 413}, {"trailing data", "{}       ", true, 413}, {"valid chunked", "{}", true, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			called := false
			r.POST("/", Body(8), func(c *gin.Context) {
				called = true
				b, err := io.ReadAll(c.Request.Body)
				if err != nil || string(b) != tc.body {
					t.Fatal("body was not preserved")
				}
				c.Status(200)
			})
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			if tc.chunked {
				req.ContentLength = -1
				req.TransferEncoding = []string{"chunked"}
			}
			res := httptest.NewRecorder()
			r.ServeHTTP(res, req)
			if res.Code != tc.status || called != (tc.status == 200) {
				t.Fatalf("status %d, handler called %v", res.Code, called)
			}
		})
	}
}

func TestRateLimitResponseAndIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name     string
		decision ratelimit.Decision
		err      error
		failOpen bool
		status   int
		retry    string
	}{
		{"limited", ratelimit.Decision{RetryAfter: 1500 * time.Millisecond}, nil, false, 429, "2"},
		{"storage failure", ratelimit.Decision{}, errors.New("unavailable"), false, 503, "1"},
		{"general fallback", ratelimit.Decision{}, errors.New("unavailable"), true, 200, ""},
		{"allowed", ratelimit.Decision{Allowed: true}, nil, false, 200, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := &fakeLimiter{decision: tc.decision, err: tc.err}
			r := gin.New()
			r.Use(func(c *gin.Context) { c.Set("user_id", int64(123)); c.Next() })
			r.POST("/", User(l, "message-write", MessageWrite, tc.failOpen), func(c *gin.Context) { c.Status(200) })
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.Header.Set("X-User-ID", "999")
			res := httptest.NewRecorder()
			r.ServeHTTP(res, req)
			if res.Code != tc.status || res.Header().Get("Retry-After") != tc.retry || l.subject != "123" || l.scope != "message-write" {
				t.Fatalf("status %d, retry %q, scope %q, subject %q", res.Code, res.Header().Get("Retry-After"), l.scope, l.subject)
			}
		})
	}
}

func TestIPLimitIgnoresUntrustedForwardedHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	l := &fakeLimiter{decision: ratelimit.Decision{Allowed: true}}
	r := gin.New()
	if err := r.SetTrustedProxies(nil); err != nil {
		t.Fatal(err)
	}
	r.POST("/", IP(l, "login-ip", LoginIP, false), func(c *gin.Context) { c.Status(200) })
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.RemoteAddr = "192.0.2.10:12345"
	req.Header.Set("X-Forwarded-For", "192.0.2.11")
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if l.subject != "192.0.2.10" {
		t.Fatalf("untrusted forwarding changed limit identity: %s", l.subject)
	}
}
