// Package limits contains the HTTP request and rate-limit policies for the API.
package limits

import (
	"bytes"
	"context"
	stderrors "errors"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/synapse/ratelimit"
)

const (
	AuthBodyBytes    = 8 * 1024
	APIBodyBytes     = 64 * 1024
	WebhookBodyBytes = 1024 * 1024
	MaxURIBytes      = 4096
)

// One token replenishes per interval. Keep the explicit burst above normal
// UI startup activity and group equivalent actions across routes.
var (
	GeneralIP          = ratelimit.Policy{Burst: 300, Interval: 20 * time.Millisecond}
	GeneralUser        = ratelimit.Policy{Burst: 200, Interval: 50 * time.Millisecond}
	LoginIP            = ratelimit.Policy{Burst: 20, Interval: 3 * time.Second}
	LoginAccount       = ratelimit.Policy{Burst: 5, Interval: 12 * time.Second}
	RegisterIP         = ratelimit.Policy{Burst: 10, Interval: 12 * time.Second}
	RegisterAccount    = ratelimit.Policy{Burst: 2, Interval: 5 * time.Minute}
	MessageWrite       = ratelimit.Policy{Burst: 12, Interval: 500 * time.Millisecond}
	MessageRead        = ratelimit.Policy{Burst: 60, Interval: 250 * time.Millisecond}
	ReadMarker         = ratelimit.Policy{Burst: 30, Interval: time.Second}
	Invite             = ratelimit.Policy{Burst: 10, Interval: 3 * time.Second}
	UserSearch         = ratelimit.Policy{Burst: 12, Interval: 500 * time.Millisecond}
	MediaUpload        = ratelimit.Policy{Burst: 12, Interval: 3 * time.Second}
	MediaComplete      = ratelimit.Policy{Burst: 30, Interval: time.Second}
	AttachmentDownload = ratelimit.Policy{Burst: 120, Interval: 100 * time.Millisecond}
	Settings           = ratelimit.Policy{Burst: 10, Interval: time.Second}
)

// Check rejects an exhausted allowance. Broad traffic guards may fail open
// during a Redis outage, while endpoint-specific security limits fail closed.
func Check(c *gin.Context, limiter ratelimit.Limiter, scope, subject string, policy ratelimit.Policy, failOpen bool) bool {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 500*time.Millisecond)
	defer cancel()
	decision, err := limiter.Allow(ctx, scope, subject, policy)
	if err != nil {
		if failOpen {
			return true
		}
		c.Header("Retry-After", "1")
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"code": "RATE_LIMIT_UNAVAILABLE", "message": "request limit temporarily unavailable"})
		return false
	}
	if decision.Allowed {
		return true
	}
	seconds := max(1, int(math.Ceil(decision.RetryAfter.Seconds())))
	c.Header("Retry-After", strconv.Itoa(seconds))
	c.Header("Cache-Control", "no-store")
	c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"code": "RATE_LIMITED", "message": "too many requests, please retry later"})
	return false
}

func IP(limiter ratelimit.Limiter, scope string, policy ratelimit.Policy, failOpen bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if Check(c, limiter, scope, ratelimit.IPSubject(c.ClientIP()), policy, failOpen) {
			c.Next()
		}
	}
}

func User(limiter ratelimit.Limiter, scope string, policy ratelimit.Policy, failOpen bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := c.GetInt64("user_id")
		if userID <= 0 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": "UNAUTHORIZED", "message": "authentication required"})
			return
		}
		if Check(c, limiter, scope, strconv.FormatInt(userID, 10), policy, failOpen) {
			c.Next()
		}
	}
}

func URI(c *gin.Context) {
	if len(c.Request.RequestURI) > MaxURIBytes {
		c.AbortWithStatusJSON(http.StatusRequestURITooLong, gin.H{"code": "URI_TOO_LONG", "message": "request URI is too long"})
		return
	}
	c.Next()
}

// Body reads at most the configured limit before the handler runs. This also
// enforces the limit for chunked bodies and for JSON with trailing data that a
// decoder may otherwise leave unread. The bounded body is restored for binding
// and webhook signature verification.
func Body(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > maxBytes {
			rejectBody(c)
			return
		}
		if c.Request.Body == nil || c.Request.Body == http.NoBody {
			c.Next()
			return
		}
		reader := http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		data, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil {
			var large *http.MaxBytesError
			if stderrors.As(err, &large) {
				rejectBody(c)
				return
			}
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "BAD_REQUEST", "message": "could not read request body"})
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(data))
		c.Next()
	}
}

func rejectBody(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"code": "PAYLOAD_TOO_LARGE", "message": "request body exceeds size limit"})
}
