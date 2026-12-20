// Package httpauth defines the browser session configuration shared by the
// HTTP API and WebSocket gateway.
package httpauth

import (
	"fmt"
	"net/url"
	"strings"
)

const (
	SessionIDHeader   = "X-Session-ID"
	SessionModeHeader = "X-Session-Mode"
	CookieMode        = "cookie"
)

// ParseAllowedOrigins accepts a comma-separated list of exact HTTP origins.
// Local development has a narrow default; wildcard origins are unsafe for
// cookie-authenticated browser requests.
func ParseAllowedOrigins(raw string) (map[string]bool, error) {
	if strings.TrimSpace(raw) == "" {
		raw = "http://localhost:3000,http://127.0.0.1:3000"
	}
	origins := make(map[string]bool)
	for index, entry := range strings.Split(raw, ",") {
		origin := strings.TrimSpace(entry)
		parsed, err := url.Parse(origin)
		if err != nil || strings.Contains(origin, "*") || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
			parsed.Hostname() == "" || parsed.User != nil || parsed.Path != "" ||
			parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" ||
			origin != parsed.Scheme+"://"+parsed.Host {
			return nil, fmt.Errorf("ALLOWED_ORIGINS must contain exact http(s) origins such as http://localhost:3000; invalid entry at position %d", index+1)
		}
		origins[origin] = true
	}
	return origins, nil
}
