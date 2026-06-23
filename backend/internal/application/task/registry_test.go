package task

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// testRegistry builds a registry with deterministic id/clock and the given executors.
func testRegistry(t *testing.T, ex Executors) *Registry {
	t.Helper()
	n := 0
	r := New(Config{
		Workers:   2,
		Executors: ex,
		NewID:     func() string { n++; return "t" + string(rune('0'+n)) },
		Now:       func() int64 { return 100 },
	})
	r.Start()
	t.Cleanup(r.Stop)
	return r
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not met within 2s")
}

func TestEnqueueRunsExecutorAndSucceeds(t *testing.T) {
	r := testRegistry(t, Executors{
		PortfolioAnalysis: func(_ context.Context, id string, onProgress func(domain.AnalysisProgress)) (string, error) {
			onProgress(domain.AnalysisProgress{Stage: domain.StageAI, Message: "ai"})
			return "run-" + id, nil
		},
	})
	id := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "p1", Label: "组合分析"})

	waitFor(t, func() bool { return r.get(id).Status == StatusSucceeded })
	if got := r.get(id).ResultRun; got != "run-p1" {
		t.Fatalf("ResultRun = %q, want run-p1", got)
	}
}

func TestConcurrencyCapQueuesThirdTask(t *testing.T) {
	release := make(chan struct{})
	r := testRegistry(t, Executors{
		PortfolioAnalysis: func(_ context.Context, _ string, _ func(domain.AnalysisProgress)) (string, error) {
			<-release
			return "ok", nil
		},
	})
	a := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "p"})
	b := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "p"})
	c := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "p"})

	waitFor(t, func() bool { return r.get(a).Status == StatusRunning && r.get(b).Status == StatusRunning })
	if r.get(c).Status != StatusQueued {
		t.Fatalf("third task status = %q, want queued", r.get(c).Status)
	}
	close(release)
}

func TestCancelRunningTask(t *testing.T) {
	started := make(chan struct{})
	r := testRegistry(t, Executors{
		PortfolioAnalysis: func(ctx context.Context, _ string, _ func(domain.AnalysisProgress)) (string, error) {
			close(started)
			<-ctx.Done() // block until canceled
			return "", ctx.Err()
		},
	})
	id := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "p"})
	<-started
	r.Cancel(id)
	waitFor(t, func() bool { return r.get(id).Status == StatusCanceled })
}

func TestRetryFailedTask(t *testing.T) {
	calls := 0
	r := testRegistry(t, Executors{
		PortfolioAnalysis: func(_ context.Context, _ string, _ func(domain.AnalysisProgress)) (string, error) {
			calls++
			if calls == 1 {
				return "", context.DeadlineExceeded
			}
			return "run-ok", nil
		},
	})
	id := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "p"})
	waitFor(t, func() bool { return r.get(id).Status == StatusFailed })

	newID, err := r.Retry(id)
	if err != nil {
		t.Fatalf("Retry error: %v", err)
	}
	if newID == id {
		t.Fatal("Retry must create a new task id")
	}
	waitFor(t, func() bool { return r.get(newID).Status == StatusSucceeded })
}

func TestClearFinishedRemovesAndPublishesRemoval(t *testing.T) {
	r := testRegistry(t, Executors{
		PortfolioAnalysis: func(_ context.Context, _ string, _ func(domain.AnalysisProgress)) (string, error) {
			return "ok", nil
		},
	})
	sub, _ := r.Subscribe()
	id := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "p"})
	waitFor(t, func() bool { return r.get(id).Status == StatusSucceeded })

	r.ClearFinished()
	waitFor(t, func() bool { return r.get(id).ID == "" })

	// drain until we see the removal event for id
	deadline := time.After(2 * time.Second)
	for {
		select {
		case ev := <-sub:
			if ev.Removed && ev.Task.ID == id {
				return
			}
		case <-deadline:
			t.Fatal("no removal event")
		}
	}
}

func TestClearRunningTaskRejected(t *testing.T) {
	release := make(chan struct{})
	r := testRegistry(t, Executors{
		PortfolioAnalysis: func(_ context.Context, _ string, _ func(domain.AnalysisProgress)) (string, error) {
			<-release
			return "ok", nil
		},
	})
	id := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "p"})
	waitFor(t, func() bool { return r.get(id).Status == StatusRunning })
	if err := r.Clear(id); err == nil {
		t.Fatal("Clear of running task should error")
	}
	close(release)
}
