package safelog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"strings"
	"testing"
)

type sensitiveError struct {
	message string
	state   string
}

func (e sensitiveError) Error() string       { return e.message }
func (e sensitiveError) SQLState() string    { return e.state }
func (e sensitiveError) HTTPStatusCode() int { return 403 }

// A LogValuer must be sanitized before it can expose its value to slog.
func (e sensitiveError) LogValue() slog.Value { return slog.StringValue(e.message) }

func TestLoggerKeepsErrorMetadataWithoutSensitiveValues(t *testing.T) {
	var output bytes.Buffer
	err := sensitiveError{message: "fixture-private-message fixture-bearer-token", state: "23505"}
	logger := New(&output).With("bound_error", err).WithGroup("operation")
	logger.Error("request failed",
		"err", fmt.Errorf("fixture-signed-url: %w", err),
		slog.Group("nested", "err", err),
		"timeout", context.DeadlineExceeded,
		"invalid_code", sensitiveError{message: "fixture-login-response", state: "fixture-token"},
		"status", 500,
	)
	got := output.String()
	for _, marker := range []string{"fixture-private-message", "fixture-bearer-token", "fixture-signed-url", "fixture-login-response", "fixture-token"} {
		if strings.Contains(got, marker) {
			t.Fatalf("log exposed %q", marker)
		}
	}
	for _, field := range []string{`"sql_state":"23505"`, `"http_status":403`, `"category":"deadline_exceeded"`, `"status":500`, `"msg":"request failed"`, `"bound_error"`, `"nested"`} {
		if !strings.Contains(got, field) {
			t.Fatalf("log missing diagnostic %s: %s", field, got)
		}
	}
}

func TestLibraryDiagnosticsDoNotLogFormattedContent(t *testing.T) {
	var output bytes.Buffer
	oldLogger := slog.Default()
	oldWriter := log.Writer()
	t.Cleanup(func() {
		slog.SetDefault(oldLogger)
		log.SetOutput(oldWriter)
	})
	Install(&output)

	log.Printf("library request: %s", "fixture-authorization-header")
	RedisLogger{}.Printf(context.Background(), "payload=fixture-private-payload")
	RedisLogger{}.Printf(context.Background(), "redis failed: %s", errors.New("fixture-redis-credential"))
	got := output.String()
	for _, marker := range []string{"fixture-authorization-header", "fixture-private-payload", "fixture-redis-credential"} {
		if strings.Contains(got, marker) {
			t.Fatalf("log exposed %q", marker)
		}
	}
	if !strings.Contains(got, "Library diagnostic") || !strings.Contains(got, "Redis client diagnostic") {
		t.Fatal("library diagnostic was lost")
	}
}
