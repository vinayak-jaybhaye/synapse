package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime"

	"github.com/gin-gonic/gin"
)

// RecoveryMiddleware recovers from request panics without logging their
// potentially sensitive values or stack arguments.
func RecoveryMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.Error("Panic recovered during request handling",
					"panic_type", fmt.Sprintf("%T", recovered),
					"stack", panicFrames(),
				)
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
					"code":    "INTERNAL_SERVER_ERROR",
					"message": "An unexpected internal server error occurred",
				})
			}
		}()
		c.Next()
	}
}

// Runtime frame metadata preserves the call sites without formatting argument
// values, panic messages or local variables.
func panicFrames() []string {
	var pcs [32]uintptr
	n := runtime.Callers(2, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])
	stack := make([]string, 0, n)
	for {
		frame, more := frames.Next()
		stack = append(stack, fmt.Sprintf("%s:%d", frame.Function, frame.Line))
		if !more {
			break
		}
	}
	return stack
}
