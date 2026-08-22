package httpapi

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// browseRequestsPerMinute is the outer ceiling every route shares. It was 60,
// which one person clicking passes without trying: the dashboard alone opens ten
// requests (overview, portfolios, batched quotes, the digest, holding news, the
// unread count, the model badge, /auth/me, the task list and its stream), quotes
// refresh every minute and the bell every thirty seconds. Six pages in a minute
// and the whole API answered 429. On this deployment it was worse — the bucket is
// keyed by IP, so several accounts behind one office address split those 60
// between them.
//
// Raising it does not loosen anything that mattered: the routes worth being
// strict about have their own tighter budgets layered on top (login, the
// assistant), and those are the ones an attacker walks. This one is a ceiling on
// hammering, at a level no human clicking can reach.
const browseRequestsPerMinute = 600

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
	ok, _ := l.take(key)
	return ok
}

// take reports whether the request is allowed and, when it is not, how much of
// the window is left. The window is fixed, so that figure is exact — and a 429
// without it leaves the client to either retry immediately (and be refused
// again) or give up.
func (l *rateLimiter) take(key string) (bool, time.Duration) {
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

	if bucket.count <= l.limit {
		return true, 0
	}
	return false, l.window - now.Sub(bucket.windowStart)
}

func (l *rateLimiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}

// simpleRateLimit builds a fixed-window limiter keyed by client IP. Each call
// site holds its own instance, so budgets do not bleed into one another:
// guessing passphrases must not spend the browsing budget, because locking
// someone out of the API is one thing but locking them out of /auth/login while
// their session has already expired leaves them with no way back in.
func simpleRateLimit(limit int, window time.Duration) gin.HandlerFunc {
	limiter := newRateLimiter(limit, window, time.Now)

	return func(c *gin.Context) {
		if allowed, retryIn := limiter.take(c.ClientIP()); !allowed {
			writeRateLimited(c, retryIn)
			return
		}

		c.Next()
	}
}

func writeRateLimited(c *gin.Context, retryIn time.Duration) {
	seconds := int(math.Ceil(retryIn.Seconds()))
	if seconds < 1 {
		seconds = 1
	}
	c.Header("Retry-After", strconv.Itoa(seconds))
	writeError(c, http.StatusTooManyRequests, "RATE_LIMITED", "请求太频繁了，请稍等一会儿再试")
	c.Abort()
}
