package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/synapse/httpauth"
)

func TestCORSRejectsUntrustedRequestsBeforeHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, origin, method string
		status               int
		called               bool
	}{
		{"trusted mutation", "http://localhost:3000", http.MethodPost, 204, true},
		{"trusted preflight", "http://localhost:3000", http.MethodOptions, 204, false},
		{"untrusted mutation", "https://evil.example", http.MethodPost, 403, false},
		{"untrusted preflight", "https://evil.example", http.MethodOptions, 403, false},
		{"null origin", "null", http.MethodPost, 403, false},
		{"native client", "", http.MethodPost, 204, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(CORSMiddleware(map[string]bool{"http://localhost:3000": true}))
			called := false
			r.POST("/", func(c *gin.Context) { called = true; c.Status(204) })
			req := httptest.NewRequest(tc.method, "/", nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			res := httptest.NewRecorder()
			r.ServeHTTP(res, req)
			if res.Code != tc.status || called != tc.called {
				t.Fatalf("status %d, handler called %v", res.Code, called)
			}
			if tc.origin == "http://localhost:3000" {
				if res.Header().Get("Access-Control-Allow-Origin") != tc.origin ||
					res.Header().Get("Access-Control-Allow-Credentials") != "true" ||
					!strings.Contains(res.Header().Get("Access-Control-Allow-Headers"), httpauth.SessionIDHeader) ||
					!strings.Contains(res.Header().Get("Access-Control-Allow-Headers"), httpauth.SessionModeHeader) {
					t.Fatal("trusted CORS response missing credential or session headers")
				}
			} else if res.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatal("untrusted or origin-less request received a CORS grant")
			}
		})
	}
}
