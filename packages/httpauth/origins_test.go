package httpauth

import "testing"

func TestParseAllowedOrigins(t *testing.T) {
	defaults, err := ParseAllowedOrigins("")
	if err != nil || len(defaults) != 2 || !defaults["http://localhost:3000"] || !defaults["http://127.0.0.1:3000"] {
		t.Fatalf("unexpected local defaults: %v, %v", defaults, err)
	}
	origins, err := ParseAllowedOrigins("https://chat.example.com, http://192.168.1.4:3000")
	if err != nil || len(origins) != 2 || !origins["https://chat.example.com"] || !origins["http://192.168.1.4:3000"] {
		t.Fatalf("unexpected configured origins: %v, %v", origins, err)
	}
	for _, raw := range []string{"*", "null", "https://*.example.com", "https://example.com/", "https://example.com?x=1", "https://user@example.com", "ws://example.com", "https://example.com,*"} {
		if _, err := ParseAllowedOrigins(raw); err == nil {
			t.Errorf("accepted invalid origin configuration %q", raw)
		}
	}
}
