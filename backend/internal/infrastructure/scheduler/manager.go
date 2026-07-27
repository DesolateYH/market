package scheduler

import (
	"context"
	"fmt"
	"log"
	"runtime/debug"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
)

// Manager is a thin, job-agnostic wrapper around robfig/cron. It maps a stable
// jobID to a cron entry so jobs can be rescheduled or removed, and runs opaque
// closures. It exposes Validate/NextRun so callers need not import the cron lib.
type Manager struct {
	cron    *cron.Cron
	mu      sync.Mutex
	entries map[string]cron.EntryID
}

func NewManager() *Manager {
	return &Manager{
		cron:    cron.New(),
		entries: make(map[string]cron.EntryID),
	}
}

// Schedule registers fn to run on the given cron expression for jobID. If jobID
// was already scheduled, the previous entry is removed first (no leak).
func (m *Manager) Schedule(jobID, expr string, fn func()) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.entries[jobID]; ok {
		m.cron.Remove(old)
		delete(m.entries, jobID)
	}
	id, err := m.cron.AddFunc(expr, recovered(jobID, fn))
	if err != nil {
		return fmt.Errorf("scheduler: schedule %s: %w", jobID, err)
	}
	m.entries[jobID] = id
	return nil
}

// recovered wraps a job closure so a panic is logged instead of propagating out
// of cron's goroutine and killing the process (cron.New uses an empty chain, so
// nothing else recovers here).
func recovered(jobID string, fn func()) func() {
	return func() {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("scheduler: job %s panicked: %v\n%s", jobID, rec, debug.Stack())
			}
		}()
		fn()
	}
}

// Unschedule removes jobID's entry if present (no-op otherwise).
func (m *Manager) Unschedule(jobID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id, ok := m.entries[jobID]; ok {
		m.cron.Remove(id)
		delete(m.entries, jobID)
	}
}

// EntryCount returns the number of scheduled jobs (for tests/diagnostics).
func (m *Manager) EntryCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.entries)
}

// Validate reports whether expr is a parseable cron expression.
func (m *Manager) Validate(expr string) error {
	if _, err := cron.ParseStandard(expr); err != nil {
		return fmt.Errorf("scheduler: invalid cron %q: %w", expr, err)
	}
	return nil
}

// NextRun returns the next activation time for expr after now.
func (m *Manager) NextRun(expr string) (time.Time, error) {
	sched, err := cron.ParseStandard(expr)
	if err != nil {
		return time.Time{}, fmt.Errorf("scheduler: invalid cron %q: %w", expr, err)
	}
	return sched.Next(time.Now()), nil
}

func (m *Manager) Start() { m.cron.Start() }

// Stop halts the scheduler and returns a context that is done once any running
// jobs complete. Callers may ignore the return (fire-and-forget) or bound their
// wait on it.
func (m *Manager) Stop() context.Context {
	return m.cron.Stop()
}
