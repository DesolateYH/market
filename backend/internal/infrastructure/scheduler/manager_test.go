package scheduler

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestManager_ScheduleRunsClosure(t *testing.T) {
	m := NewManager()
	var n atomic.Int32
	if err := m.Schedule("j1", "@every 1s", func() { n.Add(1) }); err != nil {
		t.Fatalf("Schedule: %v", err)
	}
	m.Start()
	defer m.Stop()

	time.Sleep(1300 * time.Millisecond)
	if n.Load() < 1 {
		t.Fatalf("expected closure to run at least once, got %d", n.Load())
	}
}

func TestManager_UnscheduleStopsRuns(t *testing.T) {
	m := NewManager()
	var n atomic.Int32
	if err := m.Schedule("j1", "@every 1s", func() { n.Add(1) }); err != nil {
		t.Fatalf("Schedule: %v", err)
	}
	m.Start()
	defer m.Stop()

	m.Unschedule("j1")
	before := n.Load()
	time.Sleep(1300 * time.Millisecond)
	if n.Load() != before {
		t.Fatalf("expected no further runs after Unschedule, before=%d after=%d", before, n.Load())
	}
}

func TestManager_ScheduleReplacesExisting(t *testing.T) {
	m := NewManager()
	if err := m.Schedule("j1", "@every 1h", func() {}); err != nil {
		t.Fatalf("Schedule 1: %v", err)
	}
	// Re-scheduling the same id must not leak entries.
	if err := m.Schedule("j1", "@every 2h", func() {}); err != nil {
		t.Fatalf("Schedule 2: %v", err)
	}
	if got := m.EntryCount(); got != 1 {
		t.Fatalf("expected 1 entry after reschedule, got %d", got)
	}
}

func TestManager_ValidateAndNextRun(t *testing.T) {
	m := NewManager()
	if err := m.Validate("0 16 * * *"); err != nil {
		t.Fatalf("expected valid cron, got %v", err)
	}
	if err := m.Validate("not a cron"); err == nil {
		t.Fatal("expected invalid cron error")
	}
	next, err := m.NextRun("0 16 * * *")
	if err != nil {
		t.Fatalf("NextRun: %v", err)
	}
	if next.IsZero() {
		t.Fatal("expected a non-zero next run time")
	}
}

func TestRecoveredKeepsAPanickingJobFromKillingTheProcess(t *testing.T) {
	// cron.New() installs an empty wrapper chain, so every scheduled closure
	// must be wrapped before it reaches cron's goroutine.
	ran := false
	recovered("boom", func() { panic("job blew up") })() // must not propagate
	recovered("ok", func() { ran = true })()
	if !ran {
		t.Fatal("a healthy job must still run through the wrapper")
	}
}

func TestScheduleWrapsThePanickingClosure(t *testing.T) {
	m := NewManager()
	if err := m.Schedule("boom", "* * * * *", func() { panic("nope") }); err != nil {
		t.Fatalf("Schedule: %v", err)
	}
	entries := m.cron.Entries()
	if len(entries) != 1 {
		t.Fatalf("expected one entry, got %d", len(entries))
	}
	// Running the stored job directly stands in for a cron tick; it must return.
	entries[0].Job.Run()
}
