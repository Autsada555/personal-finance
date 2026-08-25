package ratelimit

import (
	"testing"
	"time"
)

func TestFixedWindowLimitAndReset(t *testing.T) {
	now := time.Date(2026, 8, 24, 0, 0, 0, 0, time.UTC)
	limiter := New()
	limiter.now = func() time.Time { return now }
	for i := 0; i < 2; i++ {
		allowed, _ := limiter.Allow("client", 2, time.Minute)
		if !allowed {
			t.Fatal("request rejected before limit")
		}
	}
	allowed, retry := limiter.Allow("client", 2, time.Minute)
	if allowed || retry <= 0 {
		t.Fatal("request above limit accepted")
	}
	now = now.Add(time.Minute)
	allowed, _ = limiter.Allow("client", 2, time.Minute)
	if !allowed {
		t.Fatal("window did not reset")
	}
}
