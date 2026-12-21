package ratelimit

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestIPSubjects(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"192.0.2.10:1234", "192.0.2.10"},
		{"::ffff:192.0.2.10", "192.0.2.10"},
		{"[2001:db8:1:2::1234]:5678", "2001:db8:1:2::/64"},
		{"2001:db8:1:2::9876", "2001:db8:1:2::/64"},
		{"bad", "unknown"},
	} {
		if got := IPSubject(tc.input); got != tc.want {
			t.Errorf("%q -> %q, want %q", tc.input, got, tc.want)
		}
	}
	trusted, err := ParseProxyCIDRs("127.0.0.1/32, ::1/128")
	if err != nil {
		t.Fatal(err)
	}
	if got := ProxyIPSubject("127.0.0.1:8080", "192.0.2.1", trusted); got != "192.0.2.1" {
		t.Fatal("trusted proxy was ignored")
	}
	if got := ProxyIPSubject("192.0.2.2:1234", "192.0.2.1", trusted); got != "192.0.2.2" {
		t.Fatal("untrusted peer spoofed IP")
	}
	if _, err := ParseProxyCIDRs("invalid"); err == nil {
		t.Fatal("invalid proxy accepted")
	}
}

func TestRedisAllowanceAcrossInstances(t *testing.T) {
	addr := os.Getenv("TEST_RATELIMIT_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_RATELIMIT_REDIS_ADDR is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	a := redis.NewClient(&redis.Options{Addr: addr})
	defer a.Close()
	b := redis.NewClient(&redis.Options{Addr: addr})
	defer b.Close()
	instances := []Limiter{NewRedis(a), NewRedis(b)}
	scope := fmt.Sprintf("test-%d", time.Now().UnixNano())
	policy := Policy{Burst: 5, Interval: time.Minute}
	var allowed atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			d, err := instances[i%2].Allow(ctx, scope, "same-user", policy)
			if err != nil {
				t.Errorf("limit: %v", err)
				return
			}
			if d.Allowed {
				allowed.Add(1)
			} else if d.RetryAfter <= 0 {
				t.Error("missing retry time")
			}
		}(i)
	}
	wg.Wait()
	if allowed.Load() != 5 {
		t.Fatalf("allowed %d concurrent requests, want 5", allowed.Load())
	}
	if d, err := instances[1].Allow(ctx, scope, "different-user", policy); err != nil || !d.Allowed {
		t.Fatalf("other user blocked: %v", err)
	}
	if d, err := instances[1].Allow(ctx, scope+"-other", "same-user", policy); err != nil || !d.Allowed {
		t.Fatalf("unrelated scope blocked: %v", err)
	}
	short := Policy{Burst: 1, Interval: 100 * time.Millisecond}
	if d, err := instances[0].Allow(ctx, scope, "short", short); err != nil || !d.Allowed {
		t.Fatalf("first request failed: %v", err)
	}
	if d, err := instances[1].Allow(ctx, scope, "short", short); err != nil || d.Allowed {
		t.Fatalf("second request allowed: %v", err)
	}
	time.Sleep(150 * time.Millisecond)
	if d, err := instances[1].Allow(ctx, scope, "short", short); err != nil || !d.Allowed {
		t.Fatalf("allowance failed to replenish: %v", err)
	}
}
