package ratelimit

import (
	"fmt"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGetClientIP_TrustedProxyOnly(t *testing.T) {
	t.Cleanup(func() {
		ConfigureTrustedProxies([]string{"127.0.0.1/32", "::1/128", "172.16.0.0/12", "10.0.0.0/8"}, "X-Real-IP")
	})
	ConfigureTrustedProxies([]string{"127.0.0.1/32"}, "X-Real-IP")

	// 1. Trusted proxy sending X-Real-IP while attacker spoofs CF-Connecting-IP -> MUST use X-Real-IP
	r1 := httptest.NewRequest("GET", "/health", nil)
	r1.RemoteAddr = "127.0.0.1:54321"
	r1.Header.Set("CF-Connecting-IP", "1.2.3.4")
	r1.Header.Set("X-Real-IP", "203.0.113.10")
	if got := GetClientIP(r1); got != "203.0.113.10" {
		t.Fatalf("expected trusted X-Real-IP 203.0.113.10, got %s", got)
	}

	// 2. Untrusted remote IP trying to spoof X-Real-IP -> MUST ignore header
	r2 := httptest.NewRequest("GET", "/health", nil)
	r2.RemoteAddr = "198.51.100.7:54321"
	r2.Header.Set("X-Real-IP", "203.0.113.99")
	if got := GetClientIP(r2); got != "198.51.100.7" {
		t.Fatalf("expected direct RemoteAddr 198.51.100.7, got %s", got)
	}

	// 3. Invalid X-Real-IP falls back safely to RemoteAddr
	r3 := httptest.NewRequest("GET", "/health", nil)
	r3.RemoteAddr = "127.0.0.1:54321"
	r3.Header.Set("X-Real-IP", "not-an-ip")
	if got := GetClientIP(r3); got != "127.0.0.1" {
		t.Fatalf("expected fallback 127.0.0.1, got %s", got)
	}
}

func TestIPRateLimiter_BoundedKeys(t *testing.T) {
	rl := NewIPRateLimiter(5, time.Minute)
	for i := 0; i < maxRateLimitKeys+25; i++ {
		rl.Allow(fmt.Sprintf("key-%d", i))
	}
	rl.mu.Lock()
	n := len(rl.requests)
	rl.mu.Unlock()
	if n > maxRateLimitKeys {
		t.Fatalf("expected rate limiter map bounded <= %d, got %d", maxRateLimitKeys, n)
	}
}
