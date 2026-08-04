package ai

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	openai "github.com/sashabaranov/go-openai"
)

func withFastBackoff(t *testing.T) {
	t.Helper()
	original := rateLimitBackoff
	rateLimitBackoff = time.Millisecond
	t.Cleanup(func() { rateLimitBackoff = original })
}

func rateLimitErr() error {
	return &openai.APIError{HTTPStatusCode: http.StatusTooManyRequests, Message: "rate limit reached"}
}

// A screenshot import fans slices out at once, so 429 is the one error worth
// waiting out: losing a slice to it loses a band of holdings to a condition that
// clears in seconds.
func TestRetryOnRateLimitWaitsOutA429(t *testing.T) {
	withFastBackoff(t)
	calls := 0

	err := retryOnRateLimit(context.Background(), func() error {
		calls++
		if calls < 3 {
			return rateLimitErr()
		}
		return nil
	})

	if err != nil {
		t.Fatalf("expected the third attempt to succeed, got %v", err)
	}
	if calls != 3 {
		t.Fatalf("expected 3 attempts, got %d", calls)
	}
}

func TestRetryOnRateLimitGivesUpAfterTheLastAttempt(t *testing.T) {
	withFastBackoff(t)
	calls := 0

	err := retryOnRateLimit(context.Background(), func() error {
		calls++
		return rateLimitErr()
	})

	if err == nil {
		t.Fatal("expected the rate-limit error to be reported once retries run out")
	}
	if calls != rateLimitRetries+1 {
		t.Fatalf("expected %d attempts, got %d", rateLimitRetries+1, calls)
	}
}

// A bad key or a malformed request will say the same thing on a second attempt,
// and retrying it would spend the slice's deadline before reporting it.
func TestRetryOnRateLimitDoesNotRetryOtherErrors(t *testing.T) {
	withFastBackoff(t)
	calls := 0
	unauthorized := &openai.APIError{HTTPStatusCode: http.StatusUnauthorized, Message: "no api key"}

	err := retryOnRateLimit(context.Background(), func() error {
		calls++
		return unauthorized
	})

	if calls != 1 {
		t.Fatalf("expected a single attempt, got %d", calls)
	}
	if !errors.Is(err, error(unauthorized)) {
		t.Fatalf("expected the original error back, got %v", err)
	}
}

// The slice's own deadline has to win: waiting out a rate limit past it would
// hold a worker for a slice nobody will read.
func TestRetryOnRateLimitStopsWhenTheContextIsDone(t *testing.T) {
	original := rateLimitBackoff
	rateLimitBackoff = time.Hour
	t.Cleanup(func() { rateLimitBackoff = original })

	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	err := retryOnRateLimit(ctx, func() error {
		calls++
		return rateLimitErr()
	})
	elapsed := time.Since(start)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected the context error, got %v", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("expected the wait to be cut short, took %v", elapsed)
	}
	if calls != 1 {
		t.Fatalf("expected no further attempts after cancellation, got %d calls", calls)
	}
}

func TestIsRateLimitedRecognizesBothErrorShapes(t *testing.T) {
	if !isRateLimited(&openai.APIError{HTTPStatusCode: http.StatusTooManyRequests}) {
		t.Fatal("expected an APIError 429 to count as rate limited")
	}
	if !isRateLimited(&openai.RequestError{HTTPStatusCode: http.StatusTooManyRequests}) {
		t.Fatal("expected a RequestError 429 to count as rate limited")
	}
	if isRateLimited(errors.New("connection reset")) {
		t.Fatal("a transport error is not a rate limit")
	}
}
