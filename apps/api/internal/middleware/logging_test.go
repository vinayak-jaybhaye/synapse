package middleware

import (
	"bytes"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/synapse/safelog"
)

func TestRequestLogsExcludeCredentialsAndPrivateData(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var output bytes.Buffer
	oldLogger := slog.Default()
	oldWriter := log.Writer()
	t.Cleanup(func() {
		slog.SetDefault(oldLogger)
		log.SetOutput(oldWriter)
	})
	slog.SetDefault(safelog.New(&output))

	r := gin.New()
	r.Use(LoggingMiddleware(), RecoveryMiddleware())
	r.POST("/invites/:code", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"token": "fixture-login-response"})
	})
	r.GET("/panic", func(c *gin.Context) {
		panic("fixture-private-panic")
	})

	request := httptest.NewRequest(http.MethodPost, "/invites/fixture-invite-code?token=fixture-query-token&search=fixture-search-term", strings.NewReader(`{"content":"fixture-private-request"}`))
	request.Header.Set("Authorization", "Bearer fixture-header-token")
	request.AddCookie(&http.Cookie{Name: "session_token", Value: "fixture-cookie-token"})
	r.ServeHTTP(httptest.NewRecorder(), request)
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("FIXTURE_METHOD", "/fixture-unmatched-path?token=fixture-unmatched-token", nil))
	panicResponse := httptest.NewRecorder()
	r.ServeHTTP(panicResponse, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if panicResponse.Code != http.StatusInternalServerError {
		t.Fatalf("expected panic recovery to return 500, got %d", panicResponse.Code)
	}

	got := output.String()
	for _, marker := range []string{
		"fixture-invite-code", "fixture-query-token", "fixture-search-term", "fixture-private-request",
		"fixture-login-response", "fixture-header-token", "fixture-cookie-token", "FIXTURE_METHOD",
		"fixture-unmatched-path", "fixture-unmatched-token", "fixture-private-panic",
	} {
		if strings.Contains(got, marker) {
			t.Fatalf("log exposed %q", marker)
		}
	}
	for _, diagnostic := range []string{`"path":"/invites/:code"`, `"method":"POST"`, `"status":200`, `"path":"unmatched"`, `"method":"OTHER"`, `"status":500`, `"panic_type":"string"`, `"stack"`} {
		if !strings.Contains(got, diagnostic) {
			t.Fatalf("log missing diagnostic %s: %s", diagnostic, got)
		}
	}
}
