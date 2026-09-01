package task

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"runtime/debug"
	"sort"
	"sync"
	"time"

	"market-backend/internal/domain"
)

// ErrNotRetryable is handed to the user as the body of a 409, so it says which
// tasks can be retried rather than restating that this one cannot.
var ErrNotRetryable = errors.New("只有失败或已取消的任务可以重试")

type Config struct {
	Workers   int
	Executors Executors
	NewID     func() string // optional; defaults to random hex
	Now       func() int64  // optional; defaults to time.Now().Unix()
	// QueueSize bounds how many tasks may wait for a worker (default 256).
	QueueSize int
	// MaxTasks bounds how many task records are kept in memory. When exceeded,
	// the oldest terminal ones are dropped — the registry is a live view, not
	// an archive (finished runs are persisted as analysis_run rows).
	MaxTasks int
}

type Registry struct {
	mu       sync.Mutex
	tasks    map[string]*Task
	queue    chan string
	broker   *broker
	ex       Executors
	newID    func() string
	now      func() int64
	workers  int
	maxTasks int
}

func New(cfg Config) *Registry {
	newID := cfg.NewID
	if newID == nil {
		newID = randomID
	}
	now := cfg.Now
	if now == nil {
		now = func() int64 { return time.Now().Unix() }
	}
	workers := cfg.Workers
	if workers <= 0 {
		workers = 2
	}
	queueSize := cfg.QueueSize
	if queueSize <= 0 {
		queueSize = 256
	}
	maxTasks := cfg.MaxTasks
	if maxTasks <= 0 {
		maxTasks = 200
	}
	return &Registry{
		tasks:    make(map[string]*Task),
		queue:    make(chan string, queueSize),
		broker:   newBroker(),
		ex:       cfg.Executors,
		newID:    newID,
		now:      now,
		workers:  workers,
		maxTasks: maxTasks,
	}
}

func randomID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (r *Registry) Start() {
	for i := 0; i < r.workers; i++ {
		go r.worker()
	}
}

// Stop closes the queue so workers exit. In-flight executors finish on their own
// goroutine; callers do not wait (single-user local tool, in-memory state).
func (r *Registry) Stop() { close(r.queue) }

func (r *Registry) Subscribe() (<-chan Event, func()) { return r.broker.subscribe() }

func (r *Registry) Snapshot() []TaskView {
	r.mu.Lock()
	views := make([]TaskView, 0, len(r.tasks))
	for _, t := range r.tasks {
		views = append(views, t.view())
	}
	r.mu.Unlock()
	sort.Slice(views, func(i, j int) bool { return views[i].CreatedAt > views[j].CreatedAt })
	return views
}

// ErrQueueFull means the backlog is at capacity. Enqueue is called on the HTTP
// request path, so it must never park the handler waiting for a worker.
var ErrQueueFull = errors.New("任务队列已满，请等前面的任务跑完再试")

// EnqueueChecked accepts a task, or reports ErrQueueFull rather than blocking.
func (r *Registry) EnqueueChecked(spec Spec) (string, error) {
	r.mu.Lock()
	id := r.newID()
	r.tasks[id] = &Task{ID: id, Spec: spec, Status: StatusQueued, CreatedAt: r.now()}
	view := r.tasks[id].view()
	dropped := r.evictOldestTerminalLocked()
	r.mu.Unlock()

	for _, gone := range dropped {
		r.broker.publish(Event{Task: TaskView{ID: gone}, Removed: true})
	}

	select {
	case r.queue <- id:
		r.broker.publish(Event{Task: view})
		return id, nil
	default:
		r.mu.Lock()
		delete(r.tasks, id)
		r.mu.Unlock()
		return "", ErrQueueFull
	}
}

// Enqueue keeps the old signature for callers that cannot report the failure;
// a rejected task comes back as an empty id.
func (r *Registry) Enqueue(spec Spec) string {
	id, err := r.EnqueueChecked(spec)
	if err != nil {
		return ""
	}
	return id
}

// evictOldestTerminalLocked trims finished tasks down to maxTasks. Callers hold
// r.mu. Running and queued tasks are never dropped.
func (r *Registry) evictOldestTerminalLocked() []string {
	if len(r.tasks) <= r.maxTasks {
		return nil
	}
	terminal := make([]*Task, 0, len(r.tasks))
	for _, t := range r.tasks {
		if isTerminal(t.Status) {
			terminal = append(terminal, t)
		}
	}
	sort.Slice(terminal, func(i, j int) bool { return terminal[i].CreatedAt < terminal[j].CreatedAt })

	dropped := make([]string, 0)
	for _, t := range terminal {
		if len(r.tasks) <= r.maxTasks {
			break
		}
		delete(r.tasks, t.ID)
		dropped = append(dropped, t.ID)
	}
	return dropped
}

func (r *Registry) worker() {
	for id := range r.queue {
		r.run(id)
	}
}

func (r *Registry) run(id string) {
	r.mu.Lock()
	t := r.tasks[id]
	if t == nil || t.canceled { // canceled while queued
		if t != nil && t.canceled {
			t.Status = StatusCanceled
			t.FinishedAt = r.now()
		}
		view := t.viewOrEmpty()
		r.mu.Unlock()
		if view.ID != "" {
			r.broker.publish(Event{Task: view})
			r.fireTerminal(view)
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel = cancel
	t.Status = StatusRunning
	t.StartedAt = r.now()
	view := t.view()
	r.mu.Unlock()
	r.broker.publish(Event{Task: view})

	onProgress := func(p domain.AnalysisProgress) {
		r.mu.Lock()
		pc := p
		t.Progress = &pc
		v := t.view()
		r.mu.Unlock()
		r.broker.publish(Event{Task: v})
	}

	runID, err := r.safeExec(ctx, t.Spec, onProgress)

	r.mu.Lock()
	t.FinishedAt = r.now()
	t.cancel = nil
	switch {
	case ctx.Err() == context.Canceled:
		t.Status = StatusCanceled
	case err != nil:
		t.Status = StatusFailed
		t.Err = err.Error()
	default:
		t.Status = StatusSucceeded
		t.ResultRun = runID
	}
	final := t.view()
	// A finished task is what makes room, so trim here as well as on enqueue —
	// a burst that finishes and then goes quiet would otherwise stay resident.
	dropped := r.evictOldestTerminalLocked()
	r.mu.Unlock()
	r.broker.publish(Event{Task: final})
	for _, gone := range dropped {
		r.broker.publish(Event{Task: TaskView{ID: gone}, Removed: true})
	}
	r.fireTerminal(final)
}

// safeExec runs the executor with a recover: workers are bare goroutines, so a
// panic inside an executor would otherwise take the whole backend down instead
// of just failing one task.
func (r *Registry) safeExec(ctx context.Context, spec Spec, onProgress func(domain.AnalysisProgress)) (runID string, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("task %s panicked: %v\n%s", spec.Type, rec, debug.Stack())
			err = fmt.Errorf("任务执行异常：%v", rec)
		}
	}()
	return r.exec(ctx, spec, onProgress)
}

func (r *Registry) exec(ctx context.Context, spec Spec, onProgress func(domain.AnalysisProgress)) (string, error) {
	switch spec.Type {
	case TypeQuickAnalysis:
		if r.ex.QuickAnalysis == nil || spec.Quick == nil {
			return "", unconfigured(spec.Type)
		}
		return r.ex.QuickAnalysis(ctx, spec.UserID, *spec.Quick, onProgress)
	case TypePortfolioAnalysis:
		if r.ex.PortfolioAnalysis == nil {
			return "", unconfigured(spec.Type)
		}
		return r.ex.PortfolioAnalysis(ctx, spec.UserID, spec.PortfolioID, spec.Mode, onProgress)
	case TypeRecommendation:
		if r.ex.Recommendation == nil {
			return "", unconfigured(spec.Type)
		}
		return r.ex.Recommendation(ctx, spec.UserID, spec.PortfolioID)
	case TypeIndustryRecommendation:
		if r.ex.IndustryRecommendation == nil {
			return "", unconfigured(spec.Type)
		}
		return r.ex.IndustryRecommendation(ctx, spec.UserID, spec.Industry)
	case TypePortfolioImport:
		if r.ex.PortfolioImport == nil || spec.Import == nil {
			return "", unconfigured(spec.Type)
		}
		return r.ex.PortfolioImport(ctx, spec.UserID, *spec.Import, onProgress)
	default:
		return "", fmt.Errorf("未知任务类型 %q", spec.Type)
	}
}

func unconfigured(t Type) error { return fmt.Errorf("任务类型 %q 未配置执行器", t) }

func (r *Registry) fireTerminal(v TaskView) {
	if r.ex.OnTerminal != nil && isTerminal(v.Status) {
		r.ex.OnTerminal(v)
	}
}

// get / viewOrEmpty are test + internal helpers.
func (r *Registry) get(id string) Task {
	r.mu.Lock()
	defer r.mu.Unlock()
	if t := r.tasks[id]; t != nil {
		return *t
	}
	return Task{}
}

func (t *Task) viewOrEmpty() TaskView {
	if t == nil {
		return TaskView{}
	}
	return t.view()
}

// ErrTaskNotFound means the task does not exist, or belongs to someone else.
// One error for both so a caller cannot probe for other accounts' task ids —
// which is also why its text says nothing about ownership.
var ErrTaskNotFound = errors.New("任务不存在或已被清除")

// ownedBy reports whether the task exists and belongs to userID. Callers hold
// r.mu. Every task records its owner at enqueue; nothing used to check it, so a
// second account could list, cancel, retry and clear the first one's work —
// and retry re-runs the original spec, meaning the work executes as the victim
// and spends their AI credit.
func (r *Registry) ownedBy(userID, id string) *Task {
	t := r.tasks[id]
	if t == nil || t.Spec.UserID != userID {
		return nil
	}
	return t
}

// SnapshotFor lists one user's tasks, newest first.
func (r *Registry) SnapshotFor(userID string) []TaskView {
	r.mu.Lock()
	views := make([]TaskView, 0, len(r.tasks))
	for _, t := range r.tasks {
		if t.Spec.UserID == userID {
			views = append(views, t.view())
		}
	}
	r.mu.Unlock()
	sort.Slice(views, func(i, j int) bool { return views[i].CreatedAt > views[j].CreatedAt })
	return views
}

// CancelFor cancels the caller's own task.
func (r *Registry) CancelFor(userID, id string) error {
	r.mu.Lock()
	if r.ownedBy(userID, id) == nil {
		r.mu.Unlock()
		return ErrTaskNotFound
	}
	r.mu.Unlock()
	r.Cancel(id)
	return nil
}

// RetryFor re-enqueues the caller's own failed/canceled task.
func (r *Registry) RetryFor(userID, id string) (string, error) {
	r.mu.Lock()
	if r.ownedBy(userID, id) == nil {
		r.mu.Unlock()
		return "", ErrTaskNotFound
	}
	r.mu.Unlock()
	return r.Retry(id)
}

// ClearFor removes the caller's own terminal task.
func (r *Registry) ClearFor(userID, id string) error {
	r.mu.Lock()
	if r.ownedBy(userID, id) == nil {
		r.mu.Unlock()
		return ErrTaskNotFound
	}
	r.mu.Unlock()
	return r.Clear(id)
}

// ClearFinishedFor removes the caller's own terminal tasks.
func (r *Registry) ClearFinishedFor(userID string) {
	r.mu.Lock()
	ids := make([]string, 0)
	for id, t := range r.tasks {
		if t.Spec.UserID == userID && isTerminal(t.Status) {
			ids = append(ids, id)
			delete(r.tasks, id)
		}
	}
	r.mu.Unlock()
	for _, id := range ids {
		r.broker.publish(Event{Task: TaskView{ID: id}, Removed: true})
	}
}

// Cancel cancels a running task (via its context) or marks a queued task so the
// worker skips it. Idempotent; no-op on terminal tasks.
func (r *Registry) Cancel(id string) {
	r.mu.Lock()
	t := r.tasks[id]
	if t == nil || isTerminal(t.Status) {
		r.mu.Unlock()
		return
	}
	t.canceled = true
	switch t.Status {
	case StatusRunning:
		if t.cancel != nil {
			t.cancel()
		}
		r.mu.Unlock() // terminal transition + publish happens in run()
		return
	case StatusQueued:
		t.Status = StatusCanceled
		t.FinishedAt = r.now()
		view := t.view()
		r.mu.Unlock()
		r.broker.publish(Event{Task: view})
		r.fireTerminal(view)
	default:
		r.mu.Unlock()
	}
}

// Retry re-enqueues a failed/canceled task using its original spec, returning the
// new task id. The old task record is left in place (clearable).
func (r *Registry) Retry(id string) (string, error) {
	r.mu.Lock()
	t := r.tasks[id]
	if t == nil {
		r.mu.Unlock()
		return "", ErrNotRetryable
	}
	if t.Status != StatusFailed && t.Status != StatusCanceled {
		r.mu.Unlock()
		return "", ErrNotRetryable
	}
	spec := t.Spec
	r.mu.Unlock()
	return r.Enqueue(spec), nil
}

// ErrTaskActive is handed to the user as the body of a 409 by the clear route.
var ErrTaskActive = errors.New("任务还在进行中，结束后才能清除")

// Clear removes a terminal task and publishes a removal event. Errors if active.
func (r *Registry) Clear(id string) error {
	r.mu.Lock()
	t := r.tasks[id]
	if t == nil {
		r.mu.Unlock()
		return nil
	}
	if !isTerminal(t.Status) {
		r.mu.Unlock()
		return ErrTaskActive
	}
	delete(r.tasks, id)
	r.mu.Unlock()
	r.broker.publish(Event{Task: TaskView{ID: id}, Removed: true})
	return nil
}

// ClearFinished removes all terminal tasks.
func (r *Registry) ClearFinished() {
	r.mu.Lock()
	ids := make([]string, 0)
	for id, t := range r.tasks {
		if isTerminal(t.Status) {
			ids = append(ids, id)
			delete(r.tasks, id)
		}
	}
	r.mu.Unlock()
	for _, id := range ids {
		r.broker.publish(Event{Task: TaskView{ID: id}, Removed: true})
	}
}
