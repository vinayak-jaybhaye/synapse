// Package safelog configures application logging without serializing errors
// from requests, database drivers, SDKs or other untrusted sources.
package safelog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
)

// New creates the production JSON logger. Error messages can contain SQL
// parameters, credentials, request bodies or signed URLs, so record only
// diagnostic metadata for error-valued attributes.
func New(w io.Writer) *slog.Logger {
	return slog.New(safeHandler{slog.NewJSONHandler(w, nil)})
}

// Wrap the handler before slog resolves LogValuer values or serializes errors.
// An error may implement either interface and expose its raw message.
type safeHandler struct{ slog.Handler }

func (h safeHandler) Handle(ctx context.Context, record slog.Record) error {
	sanitized := slog.NewRecord(record.Time, record.Level, record.Message, record.PC)
	record.Attrs(func(attr slog.Attr) bool {
		sanitized.AddAttrs(safeAttr(attr))
		return true
	})
	return h.Handler.Handle(ctx, sanitized)
}

func (h safeHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return safeHandler{h.Handler.WithAttrs(safeAttrs(attrs))}
}

func (h safeHandler) WithGroup(name string) slog.Handler {
	return safeHandler{h.Handler.WithGroup(name)}
}

func safeAttrs(attrs []slog.Attr) []slog.Attr {
	result := make([]slog.Attr, len(attrs))
	for i, attr := range attrs {
		result[i] = safeAttr(attr)
	}
	return result
}

func safeAttr(attr slog.Attr) slog.Attr {
	if err, ok := attr.Value.Any().(error); ok && err != nil {
		attr.Value = errorMetadata(err)
		return attr
	}
	attr.Value = attr.Value.Resolve()
	if err, ok := attr.Value.Any().(error); ok && err != nil {
		attr.Value = errorMetadata(err)
	} else if attr.Value.Kind() == slog.KindGroup {
		attr.Value = slog.GroupValue(safeAttrs(attr.Value.Group())...)
	}
	return attr
}

func errorMetadata(err error) slog.Value {
	attrs := []slog.Attr{slog.String("type", fmt.Sprintf("%T", err))}
	switch {
	case errors.Is(err, context.Canceled):
		attrs = append(attrs, slog.String("category", "canceled"))
	case errors.Is(err, context.DeadlineExceeded):
		attrs = append(attrs, slog.String("category", "deadline_exceeded"))
	case errors.Is(err, sql.ErrNoRows):
		attrs = append(attrs, slog.String("category", "no_rows"))
	default:
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			attrs = append(attrs, slog.String("category", "timeout"))
		}
	}
	// PostgreSQL SQLSTATE is a five-character standardized error class/code.
	var sqlErr interface{ SQLState() string }
	if errors.As(err, &sqlErr) {
		if code := sqlErr.SQLState(); validSQLState(code) {
			attrs = append(attrs, slog.String("sql_state", code))
		}
	}
	// HTTP SDK errors may contain the full URL or response body. The status
	// is useful for diagnosis without exposing either.
	var httpErr interface{ HTTPStatusCode() int }
	if errors.As(err, &httpErr) {
		if status := httpErr.HTTPStatusCode(); status >= 100 && status <= 599 {
			attrs = append(attrs, slog.Int("http_status", status))
		}
	}
	return slog.GroupValue(attrs...)
}

func validSQLState(code string) bool {
	if len(code) != 5 {
		return false
	}
	for _, c := range code {
		if !(c >= '0' && c <= '9') && !(c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return true
}

// Install also protects legacy standard-library logging, including net/http
// and dependency diagnostics. Formatted library output has no reliable
// separation between diagnostic text and sensitive arguments.
func Install(w io.Writer) {
	logger := New(w)
	slog.SetDefault(logger)
	log.SetOutput(libraryWriter{logger: logger})
}

type libraryWriter struct {
	logger *slog.Logger
}

func (w libraryWriter) Write(p []byte) (int, error) {
	w.logger.Warn("Library diagnostic")
	return len(p), nil
}

// RedisLogger implements the go-redis logger interface. Format strings may
// themselves contain decoded Redis messages; neither they nor their arguments
// are safe to emit as arbitrary text.
type RedisLogger struct{}

func (RedisLogger) Printf(ctx context.Context, _ string, args ...any) {
	for _, arg := range args {
		if err, ok := arg.(error); ok {
			slog.WarnContext(ctx, "Redis client diagnostic", "err", err)
			return
		}
	}
	slog.WarnContext(ctx, "Redis client diagnostic")
}
