package task

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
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
	var gotUserID string
	r := testRegistry(t, Executors{
		PortfolioAnalysis: func(_ context.Context, userID, portfolioID string, _ domain.AnalysisMode, onProgress func(domain.AnalysisProgress)) (string, error) {
			gotUserID = userID
			onProgress(domain.AnalysisProgress{Stage: domain.StageAI, Message: "ai"})
			return "run-" + portfolioID, nil
		},
	})
	id := r.Enqueue(Spec{Type: TypePortfolioAnalysis, UserID: "u-42", PortfolioID: "p1", Label: "组合分析"})

	waitFor(t, func() bool { return r.get(id).Status == StatusSucceeded })
	if got := r.get(id).ResultRun; got != "run-p1" {
		t.Fatalf("ResultRun = %q, want run-p1", got)
	}
	// UserID from the Spec must be threaded through to the executor.
	if gotUserID != "u-42" {
		t.Fatalf("executor userID = %q, want u-42", gotUserID)
	}
	// And surfaced on the TaskView.
	tk := r.get(id)
	if got := tk.view().UserID; got != "u-42" {
		t.Fatalf("TaskView.UserID = %q, want u-42", got)
	}
}

func TestConcurrencyCapQueuesThirdTask(t *testing.T) {
	release := make(chan struct{})
	r := testRegistry(t, Executors{
		PortfolioAnalysis: func(_ context.Context, _, _ string, _ domain.AnalysisMode, _ func(domain.AnalysisProgress)) (string, error) {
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
		PortfolioAnalysis: func(ctx context.Context, _, _ string, _ domain.AnalysisMode, _ func(domain.AnalysisProgress)) (string, error) {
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
		PortfolioAnalysis: func(_ context.Context, _, _ string, _ domain.AnalysisMode, _ func(domain.AnalysisProgress)) (string, error) {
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
		PortfolioAnalysis: func(_ context.Context, _, _ string, _ domain.AnalysisMode, _ func(domain.AnalysisProgress)) (string, error) {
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
		PortfolioAnalysis: func(_ context.Context, _, _ string, _ domain.AnalysisMode, _ func(domain.AnalysisProgress)) (string, error) {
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

func TestEnqueueIndustryRecommendationRuns(t *testing.T) {
	var gotIndustry, gotUser string
	r := testRegistry(t, Executors{
		IndustryRecommendation: func(_ context.Context, userID, industry string) (string, error) {
			gotUser = userID
			gotIndustry = industry
			return "irun-" + industry, nil
		},
	})
	id := r.Enqueue(Spec{Type: TypeIndustryRecommendation, UserID: "u-9", Industry: "baijiu", Label: "基金发现"})
	waitFor(t, func() bool { return r.get(id).Status == StatusSucceeded })
	if r.get(id).ResultRun != "irun-baijiu" {
		t.Fatalf("ResultRun = %q, want irun-baijiu", r.get(id).ResultRun)
	}
	if gotUser != "u-9" || gotIndustry != "baijiu" {
		t.Fatalf("executor got user=%q industry=%q", gotUser, gotIndustry)
	}
}

func TestCancelQueuedTaskNeverRunsIt(t *testing.T) {
	release := make(chan struct{})
	var executed int32
	r := testRegistry(t, Executors{
		PortfolioAnalysis: func(_ context.Context, _, portfolioID string, _ domain.AnalysisMode, _ func(domain.AnalysisProgress)) (string, error) {
			atomic.AddInt32(&executed, 1)
			if portfolioID == "blocker" {
				<-release
			}
			return "ok", nil
		},
	})
	// Occupy both workers so the third task stays queued.
	r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "blocker"})
	r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "blocker"})
	queued := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "third"})
	waitFor(t, func() bool { return atomic.LoadInt32(&executed) == 2 })

	r.Cancel(queued)
	if got := r.get(queued).Status; got != StatusCanceled {
		t.Fatalf("expected a queued task to go straight to canceled, got %q", got)
	}
	close(release)
	waitFor(t, func() bool { return r.get(queued).FinishedAt != 0 })
	if atomic.LoadInt32(&executed) != 2 {
		t.Fatalf("the canceled task must never reach the executor, executed=%d", atomic.LoadInt32(&executed))
	}
}

func TestRetryRejectsATaskThatSucceeded(t *testing.T) {
	r := testRegistry(t, Executors{
		PortfolioAnalysis: func(_ context.Context, _, _ string, _ domain.AnalysisMode, _ func(domain.AnalysisProgress)) (string, error) {
			return "ok", nil
		},
	})
	id := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "p"})
	waitFor(t, func() bool { return r.get(id).Status == StatusSucceeded })

	if _, err := r.Retry(id); !errors.Is(err, ErrNotRetryable) {
		t.Fatalf("expected ErrNotRetryable for a succeeded task, got %v", err)
	}
	if _, err := r.Retry("nope"); !errors.Is(err, ErrNotRetryable) {
		t.Fatalf("expected ErrNotRetryable for an unknown task, got %v", err)
	}
}

func TestSnapshotIsNewestFirst(t *testing.T) {
	var clock int64 = 100
	n := 0
	r := New(Config{
		Workers:   1,
		Executors: Executors{},
		NewID:     func() string { n++; return "s" + string(rune('0'+n)) },
		Now:       func() int64 { clock++; return clock },
	})
	r.Start()
	t.Cleanup(r.Stop)

	first := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "p1", Label: "早"})
	second := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "p2", Label: "晚"})
	waitFor(t, func() bool { return len(r.Snapshot()) == 2 })

	views := r.Snapshot()
	if views[0].ID != second || views[1].ID != first {
		t.Fatalf("expected newest first, got %+v", views)
	}
}

func TestOnTerminalFiresOnceWithTheFinalView(t *testing.T) {
	var mu sync.Mutex
	var seen []TaskView
	r := testRegistry(t, Executors{
		PortfolioAnalysis: func(_ context.Context, _, _ string, _ domain.AnalysisMode, _ func(domain.AnalysisProgress)) (string, error) {
			return "run-1", nil
		},
		OnTerminal: func(v TaskView) {
			mu.Lock()
			seen = append(seen, v)
			mu.Unlock()
		},
	})
	id := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "p"})
	waitFor(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(seen) == 1
	})
	mu.Lock()
	defer mu.Unlock()
	if seen[0].ID != id || seen[0].Status != StatusSucceeded || seen[0].ResultRunID != "run-1" {
		t.Fatalf("unexpected terminal view: %+v", seen[0])
	}
}

func TestUnconfiguredExecutorFailsTheTaskInsteadOfCrashing(t *testing.T) {
	// Workers are bare goroutines: calling a nil executor used to panic and take
	// the whole backend down with it.
	r := testRegistry(t, Executors{})
	id := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "p"})
	waitFor(t, func() bool { return r.get(id).Status == StatusFailed })
	if msg := r.get(id).Err; !strings.Contains(msg, "未配置执行器") {
		t.Fatalf("expected a clear reason, got %q", msg)
	}
}

func TestUnknownTaskTypeFails(t *testing.T) {
	r := testRegistry(t, Executors{})
	id := r.Enqueue(Spec{Type: Type("bogus")})
	waitFor(t, func() bool { return r.get(id).Status == StatusFailed })
	if msg := r.get(id).Err; !strings.Contains(msg, "未知任务类型") {
		t.Fatalf("expected an unknown-type error, got %q", msg)
	}
}

func TestPanickingExecutorFailsOnlyThatTask(t *testing.T) {
	r := testRegistry(t, Executors{
		PortfolioAnalysis: func(_ context.Context, _, portfolioID string, _ domain.AnalysisMode, _ func(domain.AnalysisProgress)) (string, error) {
			if portfolioID == "boom" {
				panic("upstream client blew up")
			}
			return "ok", nil
		},
	})
	bad := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "boom"})
	waitFor(t, func() bool { return r.get(bad).Status == StatusFailed })
	if msg := r.get(bad).Err; !strings.Contains(msg, "upstream client blew up") {
		t.Fatalf("expected the panic value in the error, got %q", msg)
	}
	// The worker must still be alive for the next task.
	good := r.Enqueue(Spec{Type: TypePortfolioAnalysis, PortfolioID: "fine"})
	waitFor(t, func() bool { return r.get(good).Status == StatusSucceeded })
}

// Enqueue is called on the HTTP request path. With a bounded queue and no
// non-blocking send, a full queue parks the handler goroutine until a worker
// frees a slot — the browser sees a hung request, not a busy server.
func TestEnqueueRejectsWhenTheQueueIsFull(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	blocking := Executors{
		QuickAnalysis: func(context.Context, string, QuickAnalysisSpec, func(domain.AnalysisProgress)) (string, error) {
			<-release
			return "", nil
		},
	}
	r := New(Config{Workers: 1, QueueSize: 1, Executors: blocking})
	r.Start()
	defer r.Stop()

	// First task must actually reach the worker before the queue can be full,
	// otherwise this races the scheduler.
	if _, err := r.EnqueueChecked(Spec{Type: TypeQuickAnalysis, Quick: &QuickAnalysisSpec{}}); err != nil {
		t.Fatalf("enqueue running: %v", err)
	}
	waitFor(t, func() bool {
		for _, v := range r.Snapshot() {
			if v.Status == StatusRunning {
				return true
			}
		}
		return false
	})
	// Now the single queue slot.
	if _, err := r.EnqueueChecked(Spec{Type: TypeQuickAnalysis, Quick: &QuickAnalysisSpec{}}); err != nil {
		t.Fatalf("enqueue queued: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := r.EnqueueChecked(Spec{Type: TypeQuickAnalysis, Quick: &QuickAnalysisSpec{}})
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, ErrQueueFull) {
			t.Fatalf("err = %v, want ErrQueueFull", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Enqueue blocked on a full queue instead of rejecting")
	}
}

func TestFinishedTasksAgeOutOfTheRegistry(t *testing.T) {
	r := New(Config{
		Workers:  1,
		MaxTasks: 3,
		Executors: Executors{
			QuickAnalysis: func(context.Context, string, QuickAnalysisSpec, func(domain.AnalysisProgress)) (string, error) {
				return "run-1", nil
			},
		},
	})
	r.Start()
	defer r.Stop()

	for i := 0; i < 6; i++ {
		if _, err := r.EnqueueChecked(Spec{Type: TypeQuickAnalysis, Quick: &QuickAnalysisSpec{}}); err != nil {
			t.Fatalf("enqueue %d: %v", i, err)
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if len(r.Snapshot()) <= 3 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("registry kept %d tasks, want at most 3 — finished tasks never age out", len(r.Snapshot()))
}

// Every task carries the user who enqueued it, but the registry only ever
// keyed on the task id: a second account could list, cancel, retry and clear
// the first one's work. Retry is the worst of it — it re-runs the original
// spec, so the work executes as the victim, spends their AI key and writes a
// run into their account.
func TestTasksAreScopedToTheirOwner(t *testing.T) {
	blocked := make(chan struct{})
	defer close(blocked)
	r := New(Config{
		Workers: 2,
		Executors: Executors{
			QuickAnalysis: func(ctx context.Context, _ string, _ QuickAnalysisSpec, _ func(domain.AnalysisProgress)) (string, error) {
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-blocked:
					return "run", nil
				}
			},
		},
	})
	r.Start()
	defer r.Stop()

	mine, err := r.EnqueueChecked(Spec{Type: TypeQuickAnalysis, UserID: "u-me", Quick: &QuickAnalysisSpec{}})
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := r.EnqueueChecked(Spec{Type: TypeQuickAnalysis, UserID: "u-other", Quick: &QuickAnalysisSpec{}})
	if err != nil {
		t.Fatal(err)
	}

	// Listing shows only your own.
	views := r.SnapshotFor("u-me")
	if len(views) != 1 || views[0].ID != mine {
		t.Fatalf("SnapshotFor returned %+v, want only the caller's task", views)
	}

	// Cancelling someone else's is a not-found, and leaves it running.
	if err := r.CancelFor("u-me", theirs); !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("cancel of another user's task = %v, want ErrTaskNotFound", err)
	}
	for _, v := range r.SnapshotFor("u-other") {
		if v.ID == theirs && v.Status == StatusCanceled {
			t.Fatal("another user managed to cancel this task")
		}
	}

	// Retry and clear are scoped the same way.
	if _, err := r.RetryFor("u-me", theirs); !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("retry of another user's task = %v, want ErrTaskNotFound", err)
	}
	if err := r.ClearFor("u-me", theirs); !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("clear of another user's task = %v, want ErrTaskNotFound", err)
	}

	// And your own still work.
	if err := r.CancelFor("u-me", mine); err != nil {
		t.Fatalf("cancelling my own task: %v", err)
	}
}

func TestClearFinishedOnlyClearsTheCallersTasks(t *testing.T) {
	r := New(Config{
		Workers: 1,
		Executors: Executors{
			QuickAnalysis: func(context.Context, string, QuickAnalysisSpec, func(domain.AnalysisProgress)) (string, error) {
				return "run", nil
			},
		},
	})
	r.Start()
	defer r.Stop()

	for _, user := range []string{"u-me", "u-other"} {
		if _, err := r.EnqueueChecked(Spec{Type: TypeQuickAnalysis, UserID: user, Quick: &QuickAnalysisSpec{}}); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, func() bool {
		done := 0
		for _, v := range r.Snapshot() {
			if isTerminal(v.Status) {
				done++
			}
		}
		return done == 2
	})

	r.ClearFinishedFor("u-me")

	if len(r.SnapshotFor("u-me")) != 0 {
		t.Fatal("my finished tasks should be gone")
	}
	if len(r.SnapshotFor("u-other")) != 1 {
		t.Fatal("another user's finished tasks must survive my cleanup")
	}
}
