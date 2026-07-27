package httpapi

import (
	"fmt"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestRateLimiterAllowsUpToTheLimitThenBlocks(t *testing.T) {
	base := time.Date(2026, 7, 27, 9, 0, 0, 0, time.UTC)
	now := base
	limiter := newRateLimiter(3, time.Minute, func() time.Time { return now })

	for i := 1; i <= 3; i++ {
		if !limiter.allow("1.1.1.1") {
			t.Fatalf("request %d should be allowed", i)
		}
	}
	if limiter.allow("1.1.1.1") {
		t.Fatal("the 4th request in the window should be blocked")
	}
	// A different client keeps its own budget.
	if !limiter.allow("2.2.2.2") {
		t.Fatal("a different client should not inherit the block")
	}
	// The window rolls over.
	now = base.Add(time.Minute + time.Second)
	if !limiter.allow("1.1.1.1") {
		t.Fatal("a new window should reset the count")
	}
}

func TestRateLimiterEvictsIdleClients(t *testing.T) {
	base := time.Date(2026, 7, 27, 9, 0, 0, 0, time.UTC)
	now := base
	limiter := newRateLimiter(60, time.Minute, func() time.Time { return now })

	// A port scanner (or a NAT'd crowd) hits the API from many addresses once.
	for i := 0; i < 5000; i++ {
		limiter.allow(fmt.Sprintf("10.0.%d.%d", i/256, i%256))
	}

	// Long after their windows expired, one more request arrives.
	now = base.Add(10 * time.Minute)
	limiter.allow("1.1.1.1")

	if got := limiter.size(); got > 1 {
		t.Fatalf("stale buckets should be evicted, still holding %d", got)
	}
}

func TestTrustedProxyCIDRsParse(t *testing.T) {
	if err := gin.New().SetTrustedProxies(trustedProxyCIDRs); err != nil {
		t.Fatalf("trustedProxyCIDRs must stay parseable: %v", err)
	}
}
