package application

import (
	"context"
	"time"
)

// cleanupWriteTimeout bounds a detached cleanup write. It is short because the
// only thing it does is flip one row to a terminal state.
const cleanupWriteTimeout = 5 * time.Second

// cleanupContext returns a context for the write that records why an operation
// ended.
//
// The write has to outlive the cancellation that caused it. Marking a run failed
// with the very context that was just cancelled never reaches the database, so
// the row keeps its 'running' status and the page spins forever on a run that
// stopped minutes ago. That is exactly what happened to the rebalance cancelled
// at 2026-08-12 11:02:28 — every stall-failure beside it recorded correctly,
// because a stall cancels only the prompt's own child context and leaves the
// caller's alive.
//
// WithoutCancel keeps the values (request id, deadlines are re-imposed below)
// while dropping the cancellation, which is the whole point.
func cleanupContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), cleanupWriteTimeout)
}
