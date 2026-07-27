package httpapi

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type rateBucket struct {
	count       int
	windowStart time.Time
}

// rateLimiter is a fixed-window per-client counter. Idle clients are evicted
// once per window: without that, every address that ever touched the API — a
// scanner walking the internet, say — would keep a map entry forever.
type rateLimiter struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	buckets   map[string]rateBucket
	lastSweep time.Time
	now       func() time.Time
}

func newRateLimiter(limit int, window time.Duration, now func() time.Time) *rateLimiter {
	return &rateLimiter{
		limit:     limit,
		window:    window,
		buckets:   map[string]rateBucket{},
		lastSweep: now(),
		now:       now,
	}
}

func (l *rateLimiter) allow(key string) bool {
	now := l.now()

	l.mu.Lock()
	defer l.mu.Unlock()

	bucket := l.buckets[key]
	if now.Sub(bucket.windowStart) > l.window {
		bucket = rateBucket{windowStart: now}
	}
	bucket.count++
	l.buckets[key] = bucket

	// At most one O(n) pass per window, so the map only ever holds clients
	// seen in the last couple of windows.
	if now.Sub(l.lastSweep) >= l.window {
		l.lastSweep = now
		for k, b := range l.buckets {
			if now.Sub(b.windowStart) > l.window {
				delete(l.buckets, k)
			}
		}
	}

	return bucket.count <= l.limit
}

func (l *rateLimiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}

func simpleRateLimit(limit int, window time.Duration) gin.HandlerFunc {
	limiter := newRateLimiter(limit, window, time.Now)

	return func(c *gin.Context) {
		if !limiter.allow(c.ClientIP()) {
			writeError(c, http.StatusTooManyRequests, "RATE_LIMITED", "too many requests")
			c.Abort()
			return
		}

		c.Next()
	}
}
