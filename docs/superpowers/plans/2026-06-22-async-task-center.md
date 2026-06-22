# 异步任务中心 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把快速分析 / 组合分析 / 调仓建议三类 AI 操作改为后台异步任务，右下角常驻任务管理器实时展示状态、进度，支持取消 / 重试 / 清除，完成时发通知。

**Architecture:** 后端新增独立 `internal/application/task` 包：纯内存任务注册表 + 上限 2 的 worker 池 + SSE 广播器；执行器以闭包注入，包内不依赖具体业务服务。HTTP 触发端点入队即返回 `task_id`，全局 `GET /api/tasks/stream`（原生 `EventSource`）推送状态。前端用一个照搬 `theme-provider` 模式的 `TaskCenterProvider` 持有任务 map，`TaskCenter` 组件渲染右下角面板。

**Tech Stack:** Go 1.25 / Gin / SQLite(modernc) / robfig-cron（已有）；React 19 / TypeScript / Vite / React Query / sonner / vitest。后端测试用标准库 `testing` + 手写 fake（无 testify）；前端用 vitest + Testing Library。

**参考 spec:** `docs/superpowers/specs/2026-06-22-async-task-center-design.md`

---

## 文件结构

**后端（新建）**
- `backend/internal/application/task/task.go` — 任务类型、状态、`Task`、`TaskView`、`TaskSpec`、`Event`、`Executors`。
- `backend/internal/application/task/broker.go` — 订阅/发布广播器。
- `backend/internal/application/task/registry.go` — 注册表 + worker 池 + 入队/取消/重试/清除/快照。
- `backend/internal/application/task/*_test.go` — 对应单测。
- `backend/internal/infrastructure/db/migrations/007_nullable_run_portfolio.sql` — `analysis_run.portfolio_id` 改可空。
- `backend/internal/interfaces/http/handlers_task.go` — 任务 HTTP 端点。

**后端（修改）**
- `backend/internal/infrastructure/repository/analysis_run_repo.go` — 加 `CreateQuick`，读取容忍 NULL。
- `backend/internal/application/analysis_orchestrator.go` — 加 `RunQuickAndPersist` + 接口加 `CreateQuick`。
- `backend/internal/interfaces/http/handlers.go` — `bindAnalyzeCommand` 提为包级函数。
- `backend/internal/interfaces/http/handlers_stream.go` — 删除 `AnalyzePortfolioStream` / `AnalyzeStream`（保留 `sseStream` 帮助类型）。
- `backend/internal/interfaces/http/router.go` — 删旧 `/stream` 路由，加任务路由 + `TaskHandler`。
- `backend/main.go` — 构造 registry、注入执行器与通知、启动 worker、优雅停止。

**前端（新建）**
- `frontend/src/components/task-center-context.ts` — Context + `useTaskCenter`。
- `frontend/src/components/task-center-provider.tsx` — SSE 订阅 + reducer。
- `frontend/src/components/TaskCenter.tsx` — 右下角面板组件。
- `frontend/src/lib/task-api.ts` — 入队/取消/重试/清除/快照客户端。
- 对应 `*.test.ts(x)`。

**前端（修改）**
- `frontend/src/types.ts` — 加任务类型。
- `frontend/src/main.tsx` — 包 `TaskCenterProvider`。
- `frontend/src/layouts/AppLayout.tsx` — 渲染 `<TaskCenter />`。
- `frontend/src/router.tsx` — 加 `runs/:runId` 路由（无组合快速分析结果）。
- `frontend/src/pages/AnalysisRunDetailPage.tsx` — 返回链接容忍无 `id`。
- `frontend/src/pages/QuickAnalyzePage.tsx`、`PortfolioAnalyzePage.tsx`、`components/RecommendationTab.tsx` — 改为入队。

**前端（删除）**
- `frontend/src/lib/analyze-stream.ts` + `analyze-stream.test.ts`。

---

## Phase A — 后端任务包（纯内存，可独立测试）

### Task A1: 任务类型定义

**Files:**
- Create: `backend/internal/application/task/task.go`

- [ ] **Step 1: 写类型文件（纯数据声明，无独立测试；由后续任务的测试覆盖）**

```go
package task

import (
	"context"
	"sync"

	"market-backend/internal/domain"
)

type Type string

const (
	TypeQuickAnalysis     Type = "quick_analysis"
	TypePortfolioAnalysis Type = "portfolio_analysis"
	TypeRecommendation    Type = "recommendation"
)

type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusCanceled  Status = "canceled"
)

// QuickAnalysisSpec carries everything the quick-analysis executor needs.
type QuickAnalysisSpec struct {
	Holdings     []domain.Holding
	AIConfig     domain.AIConfig
	SourceConfig domain.SourceConfig
}

// Spec is the immutable description of a task, also used to re-create it on retry.
type Spec struct {
	Type        Type
	Label       string
	PortfolioID string             // portfolio_analysis / recommendation
	Quick       *QuickAnalysisSpec // quick_analysis only
}

// Task is the mutable in-memory record. cancel is set when the task starts running.
type Task struct {
	ID         string
	Spec       Spec
	Status     Status
	Progress   *domain.AnalysisProgress
	ResultRun  string
	Err        string
	CreatedAt  int64
	StartedAt  int64
	FinishedAt int64

	canceled bool
	cancel   context.CancelFunc
}

// TaskView is the JSON-serializable projection sent over HTTP/SSE.
type TaskView struct {
	ID           string `json:"id"`
	Type         Type   `json:"type"`
	Label        string `json:"label"`
	PortfolioID  string `json:"portfolio_id,omitempty"`
	Status       Status `json:"status"`
	Stage        string `json:"stage,omitempty"`
	StageMessage string `json:"stage_message,omitempty"`
	Current      int    `json:"current,omitempty"`
	Total        int    `json:"total,omitempty"`
	ResultRunID  string `json:"result_run_id,omitempty"`
	Error        string `json:"error,omitempty"`
	CreatedAt    int64  `json:"created_at"`
	StartedAt    int64  `json:"started_at,omitempty"`
	FinishedAt   int64  `json:"finished_at,omitempty"`
	CanRetry     bool   `json:"can_retry"`
}

func (t *Task) view() TaskView {
	v := TaskView{
		ID: t.ID, Type: t.Spec.Type, Label: t.Spec.Label, PortfolioID: t.Spec.PortfolioID,
		Status: t.Status, ResultRunID: t.ResultRun, Error: t.Err,
		CreatedAt: t.CreatedAt, StartedAt: t.StartedAt, FinishedAt: t.FinishedAt,
		CanRetry: t.Status == StatusFailed || t.Status == StatusCanceled,
	}
	if t.Progress != nil {
		v.Stage = string(t.Progress.Stage)
		v.StageMessage = t.Progress.Message
		v.Current = t.Progress.Current
		v.Total = t.Progress.Total
	}
	return v
}

func isTerminal(s Status) bool {
	return s == StatusSucceeded || s == StatusFailed || s == StatusCanceled
}

// Event is a single broadcast: a task view change, or a removal.
type Event struct {
	Task    TaskView `json:"task"`
	Removed bool     `json:"removed"`
}

// Executors are injected closures that run each task type. The package never
// imports concrete services. onProgress is nil-safe.
type Executors struct {
	QuickAnalysis     func(ctx context.Context, spec QuickAnalysisSpec, onProgress func(domain.AnalysisProgress)) (runID string, err error)
	PortfolioAnalysis func(ctx context.Context, portfolioID string, onProgress func(domain.AnalysisProgress)) (runID string, err error)
	Recommendation    func(ctx context.Context, portfolioID string) (runID string, err error)
	// OnTerminal is called once per task when it reaches a terminal state.
	OnTerminal func(view TaskView)
}

// guard against unused import in this file before registry.go lands.
var _ = sync.Mutex{}
```

- [ ] **Step 2: 编译通过**

Run: `cd backend && go build ./internal/application/task/`
Expected: 成功（无其他文件时本文件需可单独编译；`sync` 占位避免 unused，registry 落地后删除该占位行）。

- [ ] **Step 3: Commit**

```bash
git add backend/internal/application/task/task.go
git commit -m "feat(task): task types and view projection"
```

### Task A2: 广播器 broker

**Files:**
- Create: `backend/internal/application/task/broker.go`
- Test: `backend/internal/application/task/broker_test.go`

- [ ] **Step 1: 写失败测试**

```go
package task

import "testing"

func TestBrokerFanOut(t *testing.T) {
	b := newBroker()
	sub1, unsub1 := b.subscribe()
	sub2, _ := b.subscribe()

	b.publish(Event{Task: TaskView{ID: "a", Status: StatusRunning}})

	for i, ch := range []<-chan Event{sub1, sub2} {
		ev := <-ch
		if ev.Task.ID != "a" {
			t.Fatalf("subscriber %d got %q, want a", i, ev.Task.ID)
		}
	}

	unsub1()
	b.publish(Event{Task: TaskView{ID: "b"}}) // sub1 unsubscribed: must not panic, sub2 still gets it
	if ev := <-sub2; ev.Task.ID != "b" {
		t.Fatalf("sub2 got %q, want b", ev.Task.ID)
	}
}
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/application/task/ -run TestBrokerFanOut -v`
Expected: FAIL（`newBroker` 未定义）。

- [ ] **Step 3: 实现 broker**

```go
package task

import "sync"

// broker is a tiny in-memory pub/sub. Sends are non-blocking with a buffered
// channel; if a subscriber is too slow and its buffer fills, that single event
// is dropped (the SSE client reconciles via the snapshot on reconnect).
type broker struct {
	mu   sync.Mutex
	subs map[chan Event]struct{}
}

func newBroker() *broker {
	return &broker{subs: make(map[chan Event]struct{})}
}

func (b *broker) subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 32)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	var once sync.Once
	unsub := func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.subs, ch)
			close(ch)
			b.mu.Unlock()
		})
	}
	return ch, unsub
}

func (b *broker) publish(ev Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs {
		select {
		case ch <- ev:
		default: // drop on full
		}
	}
}
```

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd backend && go test ./internal/application/task/ -run TestBrokerFanOut -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/application/task/broker.go backend/internal/application/task/broker_test.go
git commit -m "feat(task): in-memory pub/sub broker"
```

### Task A3: Registry 入队 + worker 池 + 快照

**Files:**
- Create: `backend/internal/application/task/registry.go`
- Test: `backend/internal/application/task/registry_test.go`

- [ ] **Step 1: 写失败测试**

```go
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
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/application/task/ -run 'TestEnqueue|TestConcurrency' -v`
Expected: FAIL（`New` / `Config` / `Registry` 未定义）。

- [ ] **Step 3: 实现 registry（入队/worker/快照；取消、重试、清除在后续任务补全）**

删除 `task.go` 中的 `var _ = sync.Mutex{}` 占位行（registry 现在用到 sync）。然后创建：

```go
package task

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sort"
	"sync"
	"time"

	"market-backend/internal/domain"
)

type Config struct {
	Workers   int
	Executors Executors
	NewID     func() string    // optional; defaults to random hex
	Now       func() int64     // optional; defaults to time.Now().Unix()
}

type Registry struct {
	mu      sync.Mutex
	tasks   map[string]*Task
	queue   chan string
	broker  *broker
	ex      Executors
	newID   func() string
	now     func() int64
	workers int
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
	return &Registry{
		tasks:   make(map[string]*Task),
		queue:   make(chan string, 256),
		broker:  newBroker(),
		ex:      cfg.Executors,
		newID:   newID,
		now:     now,
		workers: workers,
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

func (r *Registry) Enqueue(spec Spec) string {
	r.mu.Lock()
	id := r.newID()
	r.tasks[id] = &Task{ID: id, Spec: spec, Status: StatusQueued, CreatedAt: r.now()}
	view := r.tasks[id].view()
	r.mu.Unlock()
	r.broker.publish(Event{Task: view})
	r.queue <- id
	return id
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

	runID, err := r.exec(ctx, t.Spec, onProgress)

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
	r.mu.Unlock()
	r.broker.publish(Event{Task: final})
	r.fireTerminal(final)
}

func (r *Registry) exec(ctx context.Context, spec Spec, onProgress func(domain.AnalysisProgress)) (string, error) {
	switch spec.Type {
	case TypeQuickAnalysis:
		return r.ex.QuickAnalysis(ctx, *spec.Quick, onProgress)
	case TypePortfolioAnalysis:
		return r.ex.PortfolioAnalysis(ctx, spec.PortfolioID, onProgress)
	case TypeRecommendation:
		return r.ex.Recommendation(ctx, spec.PortfolioID)
	default:
		return "", nil
	}
}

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
```

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd backend && go test ./internal/application/task/ -run 'TestEnqueue|TestConcurrency' -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/application/task/
git commit -m "feat(task): registry enqueue, worker pool, snapshot"
```

### Task A4: 取消（运行中 + 排队中）

**Files:**
- Modify: `backend/internal/application/task/registry.go`
- Test: `backend/internal/application/task/registry_test.go`

- [ ] **Step 1: 写失败测试**

```go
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
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/application/task/ -run TestCancelRunning -v`
Expected: FAIL（`Cancel` 未定义）。

- [ ] **Step 3: 实现 Cancel**

在 `registry.go` 追加：

```go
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
```

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd backend && go test ./internal/application/task/ -run TestCancel -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/application/task/
git commit -m "feat(task): cancel running and queued tasks"
```

### Task A5: 重试

**Files:**
- Modify: `backend/internal/application/task/registry.go`
- Test: `backend/internal/application/task/registry_test.go`

- [ ] **Step 1: 写失败测试**

```go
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
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/application/task/ -run TestRetry -v`
Expected: FAIL（`Retry` 未定义）。

- [ ] **Step 3: 实现 Retry**

```go
import "errors"

var ErrNotRetryable = errors.New("task not retryable")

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
```

> 注意：`errors` import 加到 `registry.go` 已有 import 块。

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd backend && go test ./internal/application/task/ -run TestRetry -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/application/task/
git commit -m "feat(task): retry failed/canceled tasks"
```

### Task A6: 清除（单个 + 批量已结束）

**Files:**
- Modify: `backend/internal/application/task/registry.go`
- Test: `backend/internal/application/task/registry_test.go`

- [ ] **Step 1: 写失败测试**

```go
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
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/application/task/ -run TestClear -v`
Expected: FAIL（`Clear` / `ClearFinished` 未定义）。

- [ ] **Step 3: 实现 Clear / ClearFinished**

```go
var ErrTaskActive = errors.New("task still active")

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
```

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd backend && go test ./internal/application/task/ -v`
Expected: PASS（全部 task 包测试）。

- [ ] **Step 5: Commit**

```bash
git add backend/internal/application/task/
git commit -m "feat(task): clear single and finished tasks"
```

---

## Phase B — 快速分析持久化

### Task B1: 迁移 007 — `analysis_run.portfolio_id` 改可空

**Files:**
- Create: `backend/internal/infrastructure/db/migrations/007_nullable_run_portfolio.sql`
- Test: `backend/internal/infrastructure/repository/analysis_run_repo_test.go`（新增用例；若文件不存在则创建）

- [ ] **Step 1: 写失败测试（依赖 B2 的 `CreateQuick`，先写好以驱动迁移+repo）**

```go
package repository

import (
	"context"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newTestRun(t *testing.T) *AnalysisRunRepository {
	t.Helper()
	conn, err := db.Open("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return NewAnalysisRunRepository(conn)
}

func TestCreateQuickRunWithoutPortfolio(t *testing.T) {
	repo := newTestRun(t)
	id, err := repo.CreateQuick(context.Background(), domain.TriggeredByManual)
	if err != nil {
		t.Fatalf("CreateQuick: %v", err)
	}
	if err := repo.Complete(context.Background(), id, domain.AnalysisRun{Report: "hi"}); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	run, err := repo.Get(context.Background(), id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if run.PortfolioID != "" {
		t.Fatalf("PortfolioID = %q, want empty", run.PortfolioID)
	}
	if run.Report != "hi" {
		t.Fatalf("Report = %q", run.Report)
	}
}
```

> 若 `db.Open` 的内存 DSN 写法与项目不同，参照现有 repository 测试的建库辅助函数；目标是「迁移后能插入空组合 run」。

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestCreateQuickRun -v`
Expected: FAIL（`CreateQuick` 未定义；且当前外键禁止空 portfolio）。

- [ ] **Step 3: 写迁移 007（SQLite 12 步重建表，去掉 `NOT NULL`）**

```sql
-- 007_nullable_run_portfolio.sql
-- Allow analysis_run rows without a portfolio (quick analysis). A NULL foreign
-- key is exempt from FK enforcement in SQLite.
PRAGMA foreign_keys=OFF;

CREATE TABLE analysis_run_new (
  id TEXT PRIMARY KEY,
  portfolio_id TEXT REFERENCES portfolio(id) ON DELETE CASCADE,
  triggered_by TEXT NOT NULL,
  status TEXT NOT NULL,
  started_at INTEGER NOT NULL,
  completed_at INTEGER,
  source_config_json TEXT NOT NULL DEFAULT '{}',
  holdings_json TEXT NOT NULL DEFAULT '[]',
  summary_json TEXT NOT NULL DEFAULT '{}',
  report_md TEXT NOT NULL DEFAULT '',
  warnings_json TEXT NOT NULL DEFAULT '[]',
  source_results_json TEXT NOT NULL DEFAULT '[]',
  data_sources_json TEXT NOT NULL DEFAULT '[]',
  error_message TEXT NOT NULL DEFAULT ''
);

INSERT INTO analysis_run_new SELECT * FROM analysis_run;
DROP TABLE analysis_run;
ALTER TABLE analysis_run_new RENAME TO analysis_run;

CREATE INDEX IF NOT EXISTS idx_analysis_run_portfolio_started
  ON analysis_run(portfolio_id, started_at DESC);

PRAGMA foreign_keys=ON;
```

> 确认迁移器逐文件按序执行且能跑多语句（现有迁移文件即多语句）。若迁移器在单个事务内执行而 `PRAGMA foreign_keys` 在事务内无效，则去掉两行 PRAGMA——重建表时 `analysis_run_new` 没有任何 NULL 外键行，迁移本身不触发校验，运行期由 `sqlite.go` 的 `foreign_keys(1)` 负责，空组合 run 因 portfolio_id 为 NULL 而豁免。

- [ ] **Step 4: 实现 repo `CreateQuick` + 读取容忍 NULL（与 B2 合并落地）**

见 Task B2 Step 3。

- [ ] **Step 5: 运行测试确认通过 + Commit**

Run: `cd backend && go test ./internal/infrastructure/repository/ -run TestCreateQuickRun -v`
Expected: PASS

```bash
git add backend/internal/infrastructure/db/migrations/007_nullable_run_portfolio.sql backend/internal/infrastructure/repository/analysis_run_repo_test.go
git commit -m "feat(db): migration 007 nullable analysis_run.portfolio_id"
```

### Task B2: repo `CreateQuick` + NULL 读取容忍

**Files:**
- Modify: `backend/internal/infrastructure/repository/analysis_run_repo.go`

- [ ] **Step 1: 已有 B1 的失败测试驱动**

- [ ] **Step 2: 实现 `CreateQuick` 并让读取容忍 NULL**

在 `analysis_run_repo.go`：

1. 新增方法（紧邻现有 `Create`）：

```go
// CreateQuick inserts a portfolio-less run (quick analysis). portfolio_id is NULL.
func (r *AnalysisRunRepository) CreateQuick(ctx context.Context, trigger domain.TriggeredBy) (string, error) {
	id := newID()
	_, err := r.conn.ExecContext(ctx,
		`INSERT INTO analysis_run (id, portfolio_id, triggered_by, status, started_at) VALUES (?, NULL, ?, ?, ?)`,
		id, string(trigger), string(domain.AnalysisRunRunning), time.Now().Unix())
	if err != nil {
		return "", err
	}
	return id, nil
}
```

> `newID()`、`r.conn`、状态常量、时间写法需与现有 `Create` 完全一致（照抄 `Create` 的对应片段，只把 `portfolio_id` 值改为 `NULL` 且去掉该参数）。

2. 读取行结构（`runRow`）的 `PortfolioID` 字段改为可空并归一为空串：把 `PortfolioID string \`db:"portfolio_id"\`` 改为 `PortfolioID sql.NullString \`db:"portfolio_id"\``，并在 `rowToRun` 里用 `row.PortfolioID.String` 赋值；其余引用 `row.PortfolioID` 处同步改为 `.String`。`import "database/sql"`。

3. `ListByPortfolio`、`GetLatestCompleted`、`ListCompletedHoldings` 维持 `WHERE portfolio_id = ?`，空组合 run 自动被排除——无需改。

- [ ] **Step 3: 运行测试确认通过**

Run: `cd backend && go test ./internal/infrastructure/repository/ -v`
Expected: PASS（含原有用例不回归）。

- [ ] **Step 4: Commit**

```bash
git add backend/internal/infrastructure/repository/analysis_run_repo.go
git commit -m "feat(repo): CreateQuick and NULL portfolio_id tolerance"
```

### Task B3: orchestrator `RunQuickAndPersist`

**Files:**
- Modify: `backend/internal/application/analysis_orchestrator.go`
- Test: `backend/internal/application/analysis_orchestrator_test.go`（新增用例；若无文件则创建并补最小 fake）

- [ ] **Step 1: 写失败测试**

```go
func TestRunQuickAndPersist(t *testing.T) {
	runs := &fakeRunRepo{} // implements AnalysisRunRepo incl. CreateQuick
	analyzer := analyzerFunc(func(_ context.Context, cmd AnalyzePortfolioCommand) (domain.PortfolioAnalysis, error) {
		if cmd.OnProgress != nil {
			cmd.OnProgress(domain.AnalysisProgress{Stage: domain.StageAI})
		}
		return domain.PortfolioAnalysis{Report: "R", Summary: domain.AnalysisSummary{}}, nil
	})
	o := NewAnalysisOrchestrator(AnalysisOrchestratorArgs{
		Runs:        runs,
		Analyzer:    analyzer,
		MarketCache: noopCache{},
	})
	id, err := o.RunQuickAndPersist(context.Background(), AnalyzePortfolioCommand{
		Holdings: []domain.Holding{{Code: "AAPL", Amount: 1}},
	})
	if err != nil {
		t.Fatalf("RunQuickAndPersist: %v", err)
	}
	if !runs.quickCreated {
		t.Fatal("expected CreateQuick to be called")
	}
	if runs.completedID != id || runs.completed.Report != "R" {
		t.Fatalf("run not completed with report; got id=%q report=%q", runs.completedID, runs.completed.Report)
	}
}
```

> 复用/补齐该测试文件里的 fake：`fakeRunRepo` 需实现 `Create/CreateQuick/Complete/Fail`，记录 `quickCreated/completedID/completed`；`analyzerFunc`、`noopCache` 为最小适配（`noopCache.Put` 返回 nil）。参照 `recommendation_service_test.go` 的手写 fake 风格。

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/application/ -run TestRunQuickAndPersist -v`
Expected: FAIL（`RunQuickAndPersist` / `CreateQuick` 接口方法未定义）。

- [ ] **Step 3: 实现**

1. `AnalysisRunRepo` 接口加方法：

```go
type AnalysisRunRepo interface {
	Create(ctx context.Context, portfolioID string, trigger domain.TriggeredBy) (string, error)
	CreateQuick(ctx context.Context, trigger domain.TriggeredBy) (string, error)
	Complete(ctx context.Context, id string, result domain.AnalysisRun) error
	Fail(ctx context.Context, id string, message string) error
}
```

2. 新方法（紧邻 `RunAndPersist`）：

```go
// RunQuickAndPersist runs a one-off analysis from a fully-formed command (config
// already merged by the caller) and persists it as a portfolio-less run. Returns
// the run id. On failure the run is marked failed and the error is returned.
func (o *AnalysisOrchestrator) RunQuickAndPersist(ctx context.Context, command AnalyzePortfolioCommand, onProgress ...func(domain.AnalysisProgress)) (string, error) {
	if len(command.Holdings) == 0 {
		return "", fmt.Errorf("%w: no holdings", domain.ErrInvalidHolding)
	}
	runID, err := o.runs.CreateQuick(ctx, domain.TriggeredByManual)
	if err != nil {
		return "", fmt.Errorf("orchestrator: create quick run: %w", err)
	}
	if len(onProgress) > 0 {
		command.OnProgress = onProgress[0]
	}
	analysis, err := o.analyzer.AnalyzePortfolio(ctx, command)
	if err != nil {
		if failErr := o.runs.Fail(ctx, runID, err.Error()); failErr != nil {
			return runID, errors.Join(err, failErr)
		}
		return runID, err
	}
	observedAt := time.Now().Unix()
	for _, h := range analysis.Holdings {
		if h.Quote.Code == "" {
			continue
		}
		_ = o.marketCache.Put(ctx, h.Quote, observedAt)
	}
	result := domain.AnalysisRun{
		SourceConfig:  command.SourceConfig,
		Holdings:      analysis.Holdings,
		Summary:       analysis.Summary,
		Report:        analysis.Report,
		Warnings:      analysis.Warnings,
		SourceResults: analysis.SourceResults,
		DataSources:   analysis.DataSources,
	}
	if err := o.runs.Complete(ctx, runID, result); err != nil {
		return runID, fmt.Errorf("orchestrator: complete quick run: %w", err)
	}
	return runID, nil
}
```

3. 现有 `repository.AnalysisRunRepository` 已在 B2 实现 `CreateQuick`，自动满足接口。

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd backend && go test ./internal/application/ -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/application/analysis_orchestrator.go backend/internal/application/analysis_orchestrator_test.go
git commit -m "feat(orchestrator): RunQuickAndPersist for portfolio-less analysis"
```

---

## Phase C — HTTP 端点 + 装配 + 删旧 /stream

### Task C1: `bindAnalyzeCommand` 提为包级函数

**Files:**
- Modify: `backend/internal/interfaces/http/handlers.go`

- [ ] **Step 1: 改造（无新行为，回归由现有 handler 测试保证）**

把方法 `func (h Handler) bindAnalyzeCommand(c) (...)` 改为包级函数：

```go
func bindAnalyzeCommand(c *gin.Context, settings SettingsUseCase) (application.AnalyzePortfolioCommand, bool) {
	// ... 函数体不变，但把所有 h.settingsUseCase 替换为 settings ...
}
```

并把 `Handler.AnalyzePortfolio` 内调用改为 `command, ok := bindAnalyzeCommand(c, h.settingsUseCase)`。

- [ ] **Step 2: 运行现有 handler 测试，确认不回归**

Run: `cd backend && go test ./internal/interfaces/http/ -run Analyze -v`
Expected: PASS

- [ ] **Step 3: Commit**

```bash
git add backend/internal/interfaces/http/handlers.go
git commit -m "refactor(http): make bindAnalyzeCommand a package function"
```

### Task C2: TaskHandler — 入队 / 列表 / 取消 / 重试 / 清除

**Files:**
- Create: `backend/internal/interfaces/http/handlers_task.go`
- Test: `backend/internal/interfaces/http/handlers_task_test.go`

- [ ] **Step 1: 写失败测试**

```go
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/application/task"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

func newTaskTestRouter(reg *task.Registry) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewTaskHandler(reg, nil) // settings nil: portfolio/recommendation enqueue don't need it
	g := r.Group("/api")
	g.POST("/portfolios/:id/analyze/async", h.EnqueuePortfolioAnalysis)
	g.GET("/tasks", h.List)
	g.POST("/tasks/:id/cancel", h.Cancel)
	return r
}

func TestEnqueuePortfolioAnalysisReturnsTaskID(t *testing.T) {
	reg := task.New(task.Config{Workers: 1, Executors: task.Executors{
		PortfolioAnalysis: func(_ context.Context, _ string, _ func(domain.AnalysisProgress)) (string, error) {
			return "run1", nil
		},
	}})
	reg.Start()
	defer reg.Stop()

	r := newTaskTestRouter(reg)
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/analyze/async", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", w.Code)
	}
	var body struct {
		TaskID string `json:"task_id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body.TaskID == "" {
		t.Fatal("missing task_id")
	}
}
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/interfaces/http/ -run TestEnqueuePortfolioAnalysis -v`
Expected: FAIL（`NewTaskHandler` 未定义）。

- [ ] **Step 3: 实现 handler**

```go
package httpapi

import (
	"net/http"

	"market-backend/internal/application/task"

	"github.com/gin-gonic/gin"
)

type TaskHandler struct {
	registry *task.Registry
	settings SettingsUseCase // for quick-analysis secret merge; may be nil in tests
}

func NewTaskHandler(registry *task.Registry, settings SettingsUseCase) TaskHandler {
	return TaskHandler{registry: registry, settings: settings}
}

type enqueueLabelRequest struct {
	Label string `json:"label"`
}

func (h TaskHandler) EnqueuePortfolioAnalysis(c *gin.Context) {
	var req enqueueLabelRequest
	_ = c.ShouldBindJSON(&req) // label optional
	label := req.Label
	if label == "" {
		label = "组合分析"
	}
	id := h.registry.Enqueue(task.Spec{
		Type:        task.TypePortfolioAnalysis,
		Label:       label,
		PortfolioID: c.Param("id"),
	})
	c.JSON(http.StatusAccepted, gin.H{"task_id": id})
}

func (h TaskHandler) EnqueueRecommendation(c *gin.Context) {
	var req enqueueLabelRequest
	_ = c.ShouldBindJSON(&req)
	label := req.Label
	if label == "" {
		label = "调仓建议"
	}
	id := h.registry.Enqueue(task.Spec{
		Type:        task.TypeRecommendation,
		Label:       label,
		PortfolioID: c.Param("id"),
	})
	c.JSON(http.StatusAccepted, gin.H{"task_id": id})
}

func (h TaskHandler) EnqueueQuickAnalysis(c *gin.Context) {
	command, ok := bindAnalyzeCommand(c, h.settings)
	if !ok {
		return
	}
	id := h.registry.Enqueue(task.Spec{
		Type:  task.TypeQuickAnalysis,
		Label: "快速分析",
		Quick: &task.QuickAnalysisSpec{
			Holdings:     command.Holdings,
			AIConfig:     command.AIConfig,
			SourceConfig: command.SourceConfig,
		},
	})
	c.JSON(http.StatusAccepted, gin.H{"task_id": id})
}

func (h TaskHandler) List(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"tasks": h.registry.Snapshot()})
}

func (h TaskHandler) Cancel(c *gin.Context) {
	h.registry.Cancel(c.Param("id"))
	c.Status(http.StatusNoContent)
}

func (h TaskHandler) Retry(c *gin.Context) {
	newID, err := h.registry.Retry(c.Param("id"))
	if err != nil {
		writeError(c, http.StatusConflict, "TASK_NOT_RETRYABLE", err.Error())
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"task_id": newID})
}

func (h TaskHandler) Clear(c *gin.Context) {
	if c.Query("status") == "finished" {
		h.registry.ClearFinished()
		c.Status(http.StatusNoContent)
		return
	}
	if err := h.registry.Clear(c.Param("id")); err != nil {
		writeError(c, http.StatusConflict, "TASK_ACTIVE", err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}
```

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd backend && go test ./internal/interfaces/http/ -run TestEnqueuePortfolioAnalysis -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/interfaces/http/handlers_task.go backend/internal/interfaces/http/handlers_task_test.go
git commit -m "feat(http): task enqueue/list/cancel/retry/clear handlers"
```

### Task C3: 全局 SSE 流 handler

**Files:**
- Modify: `backend/internal/interfaces/http/handlers_task.go`
- Test: `backend/internal/interfaces/http/handlers_task_test.go`

- [ ] **Step 1: 写失败测试**

```go
func TestTaskStreamEmitsSnapshotAndTaskEvents(t *testing.T) {
	release := make(chan struct{})
	reg := task.New(task.Config{Workers: 1, Executors: task.Executors{
		PortfolioAnalysis: func(_ context.Context, _ string, _ func(domain.AnalysisProgress)) (string, error) {
			<-release
			return "run1", nil
		},
	}})
	reg.Start()
	defer reg.Stop()
	id := reg.Enqueue(task.Spec{Type: task.TypePortfolioAnalysis, PortfolioID: "p1", Label: "组合分析"})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewTaskHandler(reg, nil)
	r.GET("/api/tasks/stream", h.Stream)

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/stream", nil).WithContext(ctx)
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { r.ServeHTTP(w, req); close(done) }()

	// allow the snapshot + a couple events to flush, then finish the task and stop.
	// (helper polls w.Body for the task id; close release so the run completes.)
	waitForBody := func(sub string) {
		dl := timeAfter(2)
		for {
			if strings.Contains(w.Body.String(), sub) {
				return
			}
			select {
			case <-dl:
				t.Fatalf("stream missing %q; got: %s", sub, w.Body.String())
			default:
			}
		}
	}
	waitForBody("snapshot")
	waitForBody(id)
	close(release)
	waitForBody(`"status":"succeeded"`)
	cancel()
	<-done
}
```

> `timeAfter(n)` 是测试小工具：`func timeAfter(sec int) <-chan time.Time { return time.After(time.Duration(sec) * time.Second) }`（放到测试文件，`import "time"`）。`httptest.NewRecorder()` 的 `Flush()` 是 no-op 但 body 累积可读。

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd backend && go test ./internal/interfaces/http/ -run TestTaskStream -v`
Expected: FAIL（`Stream` 未定义）。

- [ ] **Step 3: 实现 Stream（复用 `handlers_stream.go` 的 `newSSEStream`）**

```go
func (h TaskHandler) Stream(c *gin.Context) {
	stream := newSSEStream(c)
	sub, unsub := h.registry.Subscribe()
	defer unsub()

	stream.send("snapshot", gin.H{"tasks": h.registry.Snapshot()})

	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-sub:
			if !ok {
				return
			}
			if ev.Removed {
				stream.send("removed", gin.H{"id": ev.Task.ID})
			} else {
				stream.send("task", ev.Task)
			}
		}
	}
}
```

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd backend && go test ./internal/interfaces/http/ -run TestTaskStream -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/interfaces/http/handlers_task.go backend/internal/interfaces/http/handlers_task_test.go
git commit -m "feat(http): global task SSE stream"
```

### Task C4: 路由接线 + 删除旧 /stream

**Files:**
- Modify: `backend/internal/interfaces/http/router.go`
- Modify: `backend/internal/interfaces/http/handlers_stream.go`
- Delete tests: 移除 `handlers_stream_test.go` 中针对 `AnalyzePortfolioStream`/`AnalyzeStream` 的用例（若存在）。

- [ ] **Step 1: 在 `RouterArgs` 加 `TaskHandler TaskHandler`，注册路由、删旧 stream 路由**

`router.go` 改动：

1. `RouterArgs` 加字段：`TaskHandler TaskHandler`。
2. 删除这两行：
   ```go
   api.POST("/portfolio/analyze/stream", requireJSONContentType(), handler.AnalyzePortfolioStream)
   api.POST("/portfolios/:id/analyze/stream", args.PortfolioHandler.AnalyzeStream)
   ```
3. 新增（放在分析相关路由附近）：
   ```go
   api.POST("/portfolio/analyze/async", requireJSONContentType(), args.TaskHandler.EnqueueQuickAnalysis)
   api.POST("/portfolios/:id/analyze/async", args.TaskHandler.EnqueuePortfolioAnalysis)
   api.POST("/portfolios/:id/recommendations/async", args.TaskHandler.EnqueueRecommendation)
   api.GET("/tasks", args.TaskHandler.List)
   api.GET("/tasks/stream", args.TaskHandler.Stream)
   api.POST("/tasks/:id/cancel", args.TaskHandler.Cancel)
   api.POST("/tasks/:id/retry", args.TaskHandler.Retry)
   api.DELETE("/tasks/:id", args.TaskHandler.Clear)
   ```
   > `DELETE /tasks?status=finished` 与 `DELETE /tasks/:id` 复用同一 handler（`Clear` 内已分支）。Gin 中 `DELETE /tasks/:id` 已覆盖带 query 的批量清除（前端调用 `/tasks/_all?status=finished` 或直接 `/tasks/clear?status=finished`）。为避免路由参数歧义，新增显式批量路由：`api.DELETE("/tasks", args.TaskHandler.Clear)` 不可与 `/:id` 并存——改用 `api.POST("/tasks/clear-finished", args.TaskHandler.ClearFinished)`。见下方调整。

   **调整（避免路由冲突）**：批量清除单独成路由，handler 加一个方法：
   ```go
   api.POST("/tasks/clear-finished", args.TaskHandler.ClearFinished)
   ```
   并在 `handlers_task.go` 加：
   ```go
   func (h TaskHandler) ClearFinished(c *gin.Context) {
   	h.registry.ClearFinished()
   	c.Status(http.StatusNoContent)
   }
   ```
   `Clear` 方法去掉 `status=finished` 分支，只清单个。

- [ ] **Step 2: 删除 `handlers_stream.go` 中两个 handler**

删除 `AnalyzePortfolioStream`、`AnalyzeStream` 两个函数。保留 `sseStream` / `newSSEStream` / `send` / `sendError`（Stream handler 复用）。若 `sendError` 因此 unused，保留亦可（被未来复用），或一并删除以免编译告警——Go 对未使用方法不报错，保留无碍。

- [ ] **Step 3: 删除/调整旧 stream 的 handler 测试**

移除 `handlers_stream_test.go`（或其中针对已删 handler 的用例）。`PortfolioHandler` 若有 `AnalyzeStream` 方法也一并删除（`handlers_portfolio.go`），并去掉其测试。

- [ ] **Step 4: 编译 + 全量后端测试**

Run: `cd backend && go build ./... && go test ./internal/interfaces/http/ -v`
Expected: 编译通过；HTTP 测试 PASS（无对已删端点的引用）。

- [ ] **Step 5: Commit**

```bash
git add -A backend/internal/interfaces/http/
git commit -m "feat(http): wire task routes, remove per-request analyze stream"
```

### Task C5: main.go 装配

**Files:**
- Modify: `backend/main.go`

- [ ] **Step 1: 构造 registry + 注入执行器/通知 + 启动 + 优雅停止**

1. import 加 `"market-backend/internal/application/task"`。
2. 在 `orchestrator` 与 `recommendationService` 构造之后、`NewRouter` 之前插入：

```go
	taskRegistry := task.New(task.Config{
		Workers: 2,
		Executors: task.Executors{
			QuickAnalysis: func(ctx context.Context, spec task.QuickAnalysisSpec, onProgress func(domain.AnalysisProgress)) (string, error) {
				return orchestrator.RunQuickAndPersist(ctx, application.AnalyzePortfolioCommand{
					Holdings:     spec.Holdings,
					AIConfig:     spec.AIConfig,
					SourceConfig: spec.SourceConfig,
				}, onProgress)
			},
			PortfolioAnalysis: func(ctx context.Context, portfolioID string, onProgress func(domain.AnalysisProgress)) (string, error) {
				return orchestrator.RunAndPersist(ctx, portfolioID, domain.TriggeredByManual, onProgress)
			},
			Recommendation: func(ctx context.Context, portfolioID string) (string, error) {
				return recommendationService.Generate(ctx, application.GenerateRecommendationArgs{
					PortfolioID: portfolioID, TriggeredBy: domain.TriggeredByManual,
				})
			},
			OnTerminal: func(v task.TaskView) {
				severity := domain.SeverityInfo
				title := v.Label + "完成"
				if v.Status == task.StatusFailed {
					severity = domain.SeverityWarning
					title = v.Label + "失败"
				} else if v.Status == task.StatusCanceled {
					title = v.Label + "已取消"
				}
				body := "任务已" + string(v.Status)
				if v.Error != "" {
					body = v.Error
				}
				payload, _ := json.Marshal(map[string]string{
					"task_type": string(v.Type), "result_run_id": v.ResultRunID, "portfolio_id": v.PortfolioID,
				})
				_, _ = notificationService.Dispatch(context.Background(), domain.Notification{
					Kind: domain.NotificationKindSystem, Severity: severity,
					Title: title, BodyMD: body, Payload: payload,
				}, []string{"inapp"})
			},
		},
	})
	taskRegistry.Start()
```

3. `NewRouter` 的 `RouterArgs` 加：`TaskHandler: httpapi.NewTaskHandler(taskRegistry, settingsService),`。
4. 在优雅关停段（`server.Shutdown` 之后、`cronManager.Stop()` 附近）加 `taskRegistry.Stop()`（关闭队列，停止取新任务；在途任务 goroutine 自行结束，符合「不续跑」决策）。

- [ ] **Step 2: 编译 + 启动冒烟**

Run: `cd backend && go build ./... && go vet ./...`
Expected: 通过。

- [ ] **Step 3: Commit**

```bash
git add backend/main.go
git commit -m "feat(main): wire task registry, executors, completion notifications"
```

---

## Phase D — 前端类型 + API + Provider

### Task D1: 类型

**Files:**
- Modify: `frontend/src/types.ts`

- [ ] **Step 1: 追加任务类型（与后端 `TaskView` 对齐）**

```ts
export type TaskType = 'quick_analysis' | 'portfolio_analysis' | 'recommendation'
export type TaskStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled'

export type Task = {
  id: string
  type: TaskType
  label: string
  portfolio_id?: string
  status: TaskStatus
  stage?: string
  stage_message?: string
  current?: number
  total?: number
  result_run_id?: string
  error?: string
  created_at: number
  started_at?: number
  finished_at?: number
  can_retry: boolean
}
```

- [ ] **Step 2: 类型检查**

Run: `cd frontend && npx tsc -b --noEmit`
Expected: 通过。

- [ ] **Step 3: Commit**

```bash
git add frontend/src/types.ts
git commit -m "feat(types): task center types"
```

### Task D2: `lib/task-api.ts`

**Files:**
- Create: `frontend/src/lib/task-api.ts`
- Test: `frontend/src/lib/task-api.test.ts`

- [ ] **Step 1: 写失败测试**

```ts
import { afterEach, describe, expect, it, vi } from 'vitest'
import { enqueuePortfolioAnalysis, fetchTasks, cancelTask } from './task-api'

afterEach(() => vi.unstubAllGlobals())

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    headers: new Headers({ 'content-type': 'application/json' }),
    json: async () => body,
  } as unknown as Response
}

describe('task-api', () => {
  it('enqueuePortfolioAnalysis posts and returns task_id', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ task_id: 'x1' }, 202))
    vi.stubGlobal('fetch', fetchMock)
    const id = await enqueuePortfolioAnalysis('p1', '组合分析 · A')
    expect(id).toBe('x1')
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/portfolios/p1/analyze/async',
      expect.objectContaining({ method: 'POST' }),
    )
  })

  it('fetchTasks returns the tasks array', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(jsonResponse({ tasks: [{ id: 'a' }] })))
    const tasks = await fetchTasks()
    expect(tasks).toHaveLength(1)
  })

  it('cancelTask posts to cancel endpoint', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({}, 204))
    vi.stubGlobal('fetch', fetchMock)
    await cancelTask('a')
    expect(fetchMock).toHaveBeenCalledWith('/api/tasks/a/cancel', expect.objectContaining({ method: 'POST' }))
  })
})
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd frontend && npx vitest run src/lib/task-api.test.ts`
Expected: FAIL（模块不存在）。

- [ ] **Step 3: 实现**

```ts
import type { AnalyzeRequest, Task } from '../types'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? '/api'

async function postJSON<T>(path: string, body?: unknown): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? '{}' : JSON.stringify(body),
  })
  if (!res.ok) {
    const data = await res.json().catch(() => null)
    throw new Error(data?.message ?? data?.error ?? `请求失败 (${res.status})`)
  }
  const text = res.status === 204 ? '' : await res.text()
  return (text ? JSON.parse(text) : {}) as T
}

export async function enqueuePortfolioAnalysis(id: string, label?: string): Promise<string> {
  const { task_id } = await postJSON<{ task_id: string }>(`/portfolios/${id}/analyze/async`, { label })
  return task_id
}

export async function enqueueRecommendation(id: string, label?: string): Promise<string> {
  const { task_id } = await postJSON<{ task_id: string }>(`/portfolios/${id}/recommendations/async`, { label })
  return task_id
}

export async function enqueueQuickAnalysis(request: AnalyzeRequest): Promise<string> {
  const { task_id } = await postJSON<{ task_id: string }>(`/portfolio/analyze/async`, request)
  return task_id
}

export async function fetchTasks(): Promise<Task[]> {
  const res = await fetch(`${API_BASE}/tasks`)
  if (!res.ok) throw new Error(`请求失败 (${res.status})`)
  const data = await res.json()
  return (data.tasks ?? []) as Task[]
}

export async function cancelTask(id: string): Promise<void> {
  await postJSON(`/tasks/${id}/cancel`)
}

export async function retryTask(id: string): Promise<string> {
  const { task_id } = await postJSON<{ task_id: string }>(`/tasks/${id}/retry`)
  return task_id
}

export async function clearTask(id: string): Promise<void> {
  await fetch(`${API_BASE}/tasks/${id}`, { method: 'DELETE' })
}

export async function clearFinishedTasks(): Promise<void> {
  await postJSON(`/tasks/clear-finished`)
}
```

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd frontend && npx vitest run src/lib/task-api.test.ts`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/task-api.ts frontend/src/lib/task-api.test.ts
git commit -m "feat(frontend): task-api client"
```

### Task D3: TaskCenter Context + Provider

**Files:**
- Create: `frontend/src/components/task-center-context.ts`
- Create: `frontend/src/components/task-center-provider.tsx`
- Test: `frontend/src/components/task-center-provider.test.tsx`

- [ ] **Step 1: 写 context（照搬 theme-context 模式，无独立测试）**

```ts
import { createContext, useContext } from 'react'
import type { Task } from '@/types'

export type TaskCenterValue = {
  tasks: Task[]
  enqueuePortfolioAnalysis: (id: string, label?: string) => Promise<string>
  enqueueRecommendation: (id: string, label?: string) => Promise<string>
  enqueueQuickAnalysis: (request: import('@/types').AnalyzeRequest) => Promise<string>
  getTask: (id: string | null | undefined) => Task | undefined
  cancel: (id: string) => Promise<void>
  retry: (id: string) => Promise<string>
  clear: (id: string) => Promise<void>
  clearFinished: () => Promise<void>
}

export const TaskCenterContext = createContext<TaskCenterValue | null>(null)

export function useTaskCenter(): TaskCenterValue {
  const ctx = useContext(TaskCenterContext)
  if (!ctx) throw new Error('useTaskCenter must be used within TaskCenterProvider')
  return ctx
}
```

- [ ] **Step 2: 写失败测试**

```tsx
import { afterEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor, act } from '@testing-library/react'
import { TaskCenterProvider } from './task-center-provider'
import { useTaskCenter } from './task-center-context'

// Controllable EventSource mock
class MockEventSource {
  static last: MockEventSource | null = null
  listeners: Record<string, ((e: MessageEvent) => void)[]> = {}
  constructor(public url: string) { MockEventSource.last = this }
  addEventListener(type: string, cb: (e: MessageEvent) => void) {
    ;(this.listeners[type] ??= []).push(cb)
  }
  emit(type: string, data: unknown) {
    for (const cb of this.listeners[type] ?? []) cb({ data: JSON.stringify(data) } as MessageEvent)
  }
  close() {}
}

function Probe() {
  const { tasks } = useTaskCenter()
  return <div data-testid="count">{tasks.length}</div>
}

afterEach(() => vi.unstubAllGlobals())

describe('TaskCenterProvider', () => {
  it('loads snapshot then upserts task events', async () => {
    vi.stubGlobal('EventSource', MockEventSource as unknown as typeof EventSource)
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
      ok: true, status: 200, json: async () => ({ tasks: [] }),
    } as unknown as Response))

    render(
      <TaskCenterProvider>
        <Probe />
      </TaskCenterProvider>,
    )
    await waitFor(() => expect(MockEventSource.last).not.toBeNull())

    act(() => {
      MockEventSource.last!.emit('task', { id: 'a', type: 'portfolio_analysis', label: 'x', status: 'running', created_at: 1, can_retry: false })
    })
    await waitFor(() => expect(screen.getByTestId('count').textContent).toBe('1'))
  })
})
```

- [ ] **Step 3: 运行测试，确认失败**

Run: `cd frontend && npx vitest run src/components/task-center-provider.test.tsx`
Expected: FAIL（Provider 不存在）。

- [ ] **Step 4: 实现 Provider**

```tsx
import { useCallback, useEffect, useMemo, useReducer } from 'react'
import { toast } from 'sonner'
import type { AnalyzeRequest, Task } from '@/types'
import {
  cancelTask, clearFinishedTasks, clearTask, enqueuePortfolioAnalysis,
  enqueueQuickAnalysis, enqueueRecommendation, fetchTasks, retryTask,
} from '@/lib/task-api'
import { TaskCenterContext } from './task-center-context'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? '/api'

type State = Record<string, Task>
type Action =
  | { type: 'snapshot'; tasks: Task[] }
  | { type: 'upsert'; task: Task }
  | { type: 'remove'; id: string }

function reducer(state: State, action: Action): State {
  switch (action.type) {
    case 'snapshot': {
      const next: State = {}
      for (const t of action.tasks) next[t.id] = t
      return next
    }
    case 'upsert':
      return { ...state, [action.task.id]: action.task }
    case 'remove': {
      const next = { ...state }
      delete next[action.id]
      return next
    }
  }
}

const TERMINAL = new Set(['succeeded', 'failed', 'canceled'])

export function TaskCenterProvider({ children }: { children: React.ReactNode }) {
  const [state, dispatch] = useReducer(reducer, {})

  useEffect(() => {
    let closed = false
    const loadSnapshot = () => { fetchTasks().then((tasks) => { if (!closed) dispatch({ type: 'snapshot', tasks }) }).catch(() => {}) }
    loadSnapshot()

    const es = new EventSource(`${API_BASE}/tasks/stream`)
    es.addEventListener('snapshot', (e) => {
      dispatch({ type: 'snapshot', tasks: JSON.parse((e as MessageEvent).data).tasks ?? [] })
    })
    es.addEventListener('task', (e) => {
      const task = JSON.parse((e as MessageEvent).data) as Task
      dispatch({ type: 'upsert', task })
      if (TERMINAL.has(task.status)) {
        if (task.status === 'succeeded') toast.success(`${task.label}完成`)
        else if (task.status === 'failed') toast.error(`${task.label}失败：${task.error ?? ''}`)
      }
    })
    es.addEventListener('removed', (e) => {
      dispatch({ type: 'remove', id: JSON.parse((e as MessageEvent).data).id })
    })
    es.addEventListener('open', loadSnapshot) // resync after reconnect

    return () => { closed = true; es.close() }
  }, [])

  const tasks = useMemo(
    () => Object.values(state).sort((a, b) => b.created_at - a.created_at),
    [state],
  )
  const getTask = useCallback((id: string | null | undefined) => (id ? state[id] : undefined), [state])

  const value = useMemo(
    () => ({
      tasks,
      enqueuePortfolioAnalysis,
      enqueueRecommendation,
      enqueueQuickAnalysis: (request: AnalyzeRequest) => enqueueQuickAnalysis(request),
      getTask,
      cancel: cancelTask,
      retry: retryTask,
      clear: clearTask,
      clearFinished: clearFinishedTasks,
    }),
    [tasks, getTask],
  )

  return <TaskCenterContext.Provider value={value}>{children}</TaskCenterContext.Provider>
}
```

- [ ] **Step 5: 运行测试，确认通过**

Run: `cd frontend && npx vitest run src/components/task-center-provider.test.tsx`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add frontend/src/components/task-center-context.ts frontend/src/components/task-center-provider.tsx frontend/src/components/task-center-provider.test.tsx
git commit -m "feat(frontend): TaskCenterProvider with SSE subscription"
```

---

## Phase E — 右下角任务管理器组件 + 挂载

### Task E1: `TaskCenter.tsx`

**Files:**
- Create: `frontend/src/components/TaskCenter.tsx`
- Test: `frontend/src/components/TaskCenter.test.tsx`

- [ ] **Step 1: 写失败测试**

```tsx
import { describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { TaskCenterContext, type TaskCenterValue } from './task-center-context'
import { TaskCenter } from './TaskCenter'
import type { Task } from '@/types'

function renderWith(tasks: Task[]) {
  const value: TaskCenterValue = {
    tasks,
    enqueuePortfolioAnalysis: vi.fn(), enqueueRecommendation: vi.fn(), enqueueQuickAnalysis: vi.fn(),
    getTask: () => undefined, cancel: vi.fn(), retry: vi.fn(), clear: vi.fn(), clearFinished: vi.fn(),
  } as unknown as TaskCenterValue
  return render(
    <MemoryRouter>
      <TaskCenterContext.Provider value={value}><TaskCenter /></TaskCenterContext.Provider>
    </MemoryRouter>,
  )
}

describe('TaskCenter', () => {
  it('shows active count when there are running tasks', () => {
    renderWith([{ id: 'a', type: 'portfolio_analysis', label: '组合分析', status: 'running', created_at: 1, can_retry: false }])
    expect(screen.getByText('1')).toBeInTheDocument()
  })

  it('renders nothing visible when there are no tasks', () => {
    const { container } = renderWith([])
    expect(container.textContent).not.toContain('组合分析')
  })
})
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `cd frontend && npx vitest run src/components/TaskCenter.test.tsx`
Expected: FAIL（组件不存在）。

- [ ] **Step 3: 实现组件**

```tsx
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ListChecks, Loader2, X, RotateCcw, Ban } from 'lucide-react'
import { cn } from '@/lib/utils'
import { useTaskCenter } from './task-center-context'
import type { Task } from '@/types'

function resultPath(t: Task): string | null {
  if (!t.result_run_id && t.type !== 'recommendation') return null
  if (t.type === 'recommendation') return t.portfolio_id ? `/portfolios/${t.portfolio_id}` : null
  if (t.type === 'portfolio_analysis') return `/portfolios/${t.portfolio_id}/runs/${t.result_run_id}`
  return `/runs/${t.result_run_id}` // quick_analysis
}

const STATUS_LABEL: Record<Task['status'], string> = {
  queued: '排队中', running: '进行中', succeeded: '已完成', failed: '失败', canceled: '已取消',
}

export function TaskCenter() {
  const { tasks, cancel, retry, clear, clearFinished } = useTaskCenter()
  const [open, setOpen] = useState(false)
  const navigate = useNavigate()

  const active = tasks.filter((t) => t.status === 'running' || t.status === 'queued').length
  if (tasks.length === 0) return null

  return (
    <div className="fixed bottom-4 right-4 z-50 w-80 max-w-[calc(100vw-2rem)]">
      {open && (
        <div className="mb-2 max-h-[60vh] overflow-auto rounded-lg border border-border bg-card shadow-lg">
          <div className="flex items-center justify-between border-b border-border px-3 py-2 text-sm font-medium">
            <span>任务</span>
            <button className="text-xs text-muted-foreground hover:text-foreground" onClick={() => clearFinished()}>
              清除已完成
            </button>
          </div>
          <ul className="divide-y divide-border">
            {tasks.map((t) => {
              const path = resultPath(t)
              return (
                <li key={t.id} className="px-3 py-2 text-sm">
                  <div className="flex items-center justify-between gap-2">
                    <button
                      className={cn('truncate text-left', path && 'hover:underline')}
                      disabled={!path}
                      onClick={() => path && navigate(path)}
                    >
                      {t.label}
                    </button>
                    <span className="shrink-0 text-xs text-muted-foreground">{STATUS_LABEL[t.status]}</span>
                  </div>
                  {(t.status === 'running' || t.status === 'queued') && (
                    <div className="mt-1 flex items-center gap-2 text-xs text-muted-foreground">
                      {t.status === 'running' && <Loader2 className="h-3 w-3 animate-spin" />}
                      <span className="truncate">
                        {t.stage_message || (t.total ? `${t.current}/${t.total}` : '处理中…')}
                      </span>
                    </div>
                  )}
                  {t.status === 'failed' && t.error && <p className="mt-1 truncate text-xs text-destructive">{t.error}</p>}
                  <div className="mt-1 flex gap-3 text-xs">
                    {(t.status === 'running' || t.status === 'queued') && (
                      <button className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground" onClick={() => cancel(t.id)}>
                        <Ban className="h-3 w-3" />取消
                      </button>
                    )}
                    {t.can_retry && (
                      <button className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground" onClick={() => retry(t.id)}>
                        <RotateCcw className="h-3 w-3" />重试
                      </button>
                    )}
                    {(t.status === 'succeeded' || t.status === 'failed' || t.status === 'canceled') && (
                      <button className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground" onClick={() => clear(t.id)}>
                        <X className="h-3 w-3" />清除
                      </button>
                    )}
                  </div>
                </li>
              )
            })}
          </ul>
        </div>
      )}
      <button
        onClick={() => setOpen((v) => !v)}
        className="ml-auto flex items-center gap-2 rounded-full border border-border bg-card px-4 py-2 text-sm shadow-lg hover:bg-accent"
      >
        {active > 0 ? <Loader2 className="h-4 w-4 animate-spin text-primary" /> : <ListChecks className="h-4 w-4" />}
        <span>任务</span>
        {active > 0 && <span className="rounded-full bg-primary px-1.5 text-xs text-primary-foreground">{active}</span>}
      </button>
    </div>
  )
}
```

- [ ] **Step 4: 运行测试，确认通过**

Run: `cd frontend && npx vitest run src/components/TaskCenter.test.tsx`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add frontend/src/components/TaskCenter.tsx frontend/src/components/TaskCenter.test.tsx
git commit -m "feat(frontend): bottom-right TaskCenter widget"
```

### Task E2: 挂载 Provider + Widget + 路由

**Files:**
- Modify: `frontend/src/main.tsx`
- Modify: `frontend/src/layouts/AppLayout.tsx`
- Modify: `frontend/src/router.tsx`
- Modify: `frontend/src/pages/AnalysisRunDetailPage.tsx`

- [ ] **Step 1: main.tsx 包 Provider**

把 `RouterProvider` 用 `TaskCenterProvider` 包起来（放在 `QueryClientProvider` 内、`RouterProvider` 外，使其在 Router 之外、但可被路由内组件消费——实际需在 Router 之外提供 context，但 `TaskCenter` 用 `useNavigate` 必须在 Router 内。解决：Provider 放在 Router 外提供 context，`TaskCenter` 渲染在 `AppLayout`（Router 内）即可同时拿到 context 和导航）：

```tsx
import { TaskCenterProvider } from '@/components/task-center-provider'
// ...
  <ThemeProvider>
    <QueryClientProvider client={queryClient}>
      <TaskCenterProvider>
        <RouterProvider router={router} />
        <Toaster richColors closeButton position="top-right" />
      </TaskCenterProvider>
    </QueryClientProvider>
  </ThemeProvider>
```

- [ ] **Step 2: AppLayout 渲染 `<TaskCenter />`**

在 `AppLayout` 的最外层 `<div>` 内、`</div>` 收尾前加 `<TaskCenter />`（fixed 定位，不影响布局）：

```tsx
import { TaskCenter } from '@/components/TaskCenter'
// ... 在 return 的根 div 末尾、关闭标签前：
      <TaskCenter />
    </div>
```

- [ ] **Step 3: router.tsx 加无组合 run 路由**

在 children 数组加：

```tsx
import { AnalysisRunDetailPage } from '@/pages/AnalysisRunDetailPage' // 已 import
// ...
      { path: 'runs/:runId', element: <AnalysisRunDetailPage /> },
```

- [ ] **Step 4: AnalysisRunDetailPage 返回链接容忍无 id**

把返回按钮改为：

```tsx
<Button asChild variant="outline">
  <Link to={id ? `/portfolios/${id}/history` : '/quick-analyze'}>返回</Link>
</Button>
```

- [ ] **Step 5: 类型检查 + 现有布局测试**

Run: `cd frontend && npx tsc -b --noEmit && npx vitest run src/layouts/AppLayout.test.tsx`
Expected: 通过（若 AppLayout 测试因缺 Provider 报错，按测试内 render 包装补 `TaskCenterContext.Provider` 或 mock，参照 E1 测试的包装方式）。

- [ ] **Step 6: Commit**

```bash
git add frontend/src/main.tsx frontend/src/layouts/AppLayout.tsx frontend/src/router.tsx frontend/src/pages/AnalysisRunDetailPage.tsx
git commit -m "feat(frontend): mount TaskCenter provider, widget, portfolio-less run route"
```

---

## Phase F — 页面接入 + 删除旧 stream 客户端

### Task F1: QuickAnalyzePage 改入队

**Files:**
- Modify: `frontend/src/pages/QuickAnalyzePage.tsx`

- [ ] **Step 1: 改为入队 + 按 task_id 读进度/结果**

要点：
- 移除 `import { analyzePortfolioStream } from '@/lib/analyze-stream'`。
- 用 `useTaskCenter()` 拿 `enqueueQuickAnalysis` 和 `getTask`。
- `handleAnalyze` 调 `enqueueQuickAnalysis(request)` 得 `taskId`，存入 `useState`。
- 用 `getTask(taskId)` 派生 `isAnalyzing`（status 为 queued/running）与 `progress`（由 task.stage/stage_message/current/total 组装成 `AnalysisProgress`）。
- 完成（status==='succeeded'）后用 `task.result_run_id` 经 React Query `getRun` 拉报告渲染（复用 `ReportPanel`），或直接提示「已完成，点右下角任务查看」。最小实现：完成后用 `useQuery(['run', runId], () => getRun(runId))` 渲染 `ReportPanel`/`SummaryCard`。

替换后的关键片段：

```tsx
import { useTaskCenter } from '@/components/task-center-context'
import { getRun } from '@/lib/portfolio-api'
// ...
  const { enqueueQuickAnalysis, getTask } = useTaskCenter()
  const [taskId, setTaskId] = useState<string | null>(null)
  const task = getTask(taskId)
  const isAnalyzing = task?.status === 'queued' || task?.status === 'running'
  const progress: AnalysisProgress | null = task && task.stage
    ? { stage: task.stage as AnalysisProgress['stage'], message: task.stage_message ?? '', current: task.current, total: task.total }
    : null
  const runId = task?.status === 'succeeded' ? task.result_run_id ?? null : null
  const { data: run } = useQuery({ queryKey: ['run', runId], queryFn: () => getRun(runId!), enabled: !!runId })

  const handleAnalyze = async () => {
    if (!aiConfigured) { setError('请先在 /settings 配置 AI'); return }
    const parsed = parseHoldingDrafts(holdings)
    if (parsed.error) { setError(parsed.error); return }
    setError('')
    try {
      const id = await enqueueQuickAnalysis({
        holdings: parsed.holdings,
        ai_config: { base_url: settings!.ai_config.base_url, api_key: '', model_name: settings!.ai_config.model_name, tushare_token: '', provider: settings!.ai_config.provider, acp_config: settings!.ai_config.acp_config },
        source_config: settings!.source_config,
      })
      setTaskId(id)
    } catch (err) { const m = getApiErrorMessage(err); setError(m); toast.error(m) }
  }
```

渲染区：`<SummaryCard>` / `<SourceResultsPanel>` 改用 `run`（`run?.summary`/`run?.source_results` —— 注意 `AnalysisRun` 与 `PortfolioAnalysis` 字段名差异，按 `getRun` 返回的 `AnalysisRun` 类型取用，缺字段则只渲染 `ReportPanel report={run?.report ?? ''}`）；`<ReportPanel report={run?.report ?? ''} isAnalyzing={!!isAnalyzing} progress={progress} />`。

> 说明：完成提示 toast 已由 Provider 统一弹出，页面内不再自行 `toast.success`。

- [ ] **Step 2: 类型检查 + 该页相关测试（若有）**

Run: `cd frontend && npx tsc -b --noEmit`
Expected: 通过。

- [ ] **Step 3: Commit**

```bash
git add frontend/src/pages/QuickAnalyzePage.tsx
git commit -m "feat(frontend): quick analyze enqueues a background task"
```

### Task F2: PortfolioAnalyzePage 改入队

**Files:**
- Modify: `frontend/src/pages/PortfolioAnalyzePage.tsx`

- [ ] **Step 1: 改造**

要点：
- 移除 `import { analyzePortfolioByIdStream } from '@/lib/analyze-stream'`。
- 用 `useTaskCenter()`：`enqueuePortfolioAnalysis(id, '组合分析 · ' + (portfolio?.name ?? ''))` 入队，存 `taskId`。
- `task = getTask(taskId)`；`isAnalyzing = queued/running`；`progress` 同 F1 组装；完成后 `runId = task.result_run_id`，沿用现有 `<RunResult runId={runId} />`。

关键片段：

```tsx
import { useTaskCenter } from '@/components/task-center-context'
// ...
  const { enqueuePortfolioAnalysis, getTask } = useTaskCenter()
  const [taskId, setTaskId] = useState<string | null>(null)
  const task = getTask(taskId)
  const isAnalyzing = task?.status === 'queued' || task?.status === 'running'
  const progress: AnalysisProgress | null = task && task.stage
    ? { stage: task.stage as AnalysisProgress['stage'], message: task.stage_message ?? '', current: task.current, total: task.total }
    : null
  const runId = task?.status === 'succeeded' ? task.result_run_id ?? null : null

  const onAnalyze = async () => {
    setError('')
    try {
      const id = await enqueuePortfolioAnalysis(params.id!, '组合分析 · ' + (portfolio?.name ?? ''))
      setTaskId(id)
      queryClient.invalidateQueries({ queryKey: ['runs', params.id] })
    } catch (err) { const m = getApiErrorMessage(err); setError(m); toast.error(m) }
  }
```

> 用 `useParams()` 得到 `params.id`（现有代码已有 `const { id } = useParams()`，可直接用 `id`）。按钮 `onClick={onAnalyze}`，`disabled` 用 `isAnalyzing || !aiConfigured`。渲染：`{isAnalyzing && <ReportPanel report="" isAnalyzing progress={progress} />}`、`{runId && <RunResult runId={runId} />}`。移除原 `useMutation` 块。

- [ ] **Step 2: 类型检查**

Run: `cd frontend && npx tsc -b --noEmit`
Expected: 通过。

- [ ] **Step 3: Commit**

```bash
git add frontend/src/pages/PortfolioAnalyzePage.tsx
git commit -m "feat(frontend): portfolio analyze enqueues a background task"
```

### Task F3: RecommendationTab 改入队

**Files:**
- Modify: `frontend/src/components/RecommendationTab.tsx`
- Modify: `frontend/src/components/RecommendationTab.test.tsx`（按需更新断言）

- [ ] **Step 1: 改造**

要点：
- 找到现有「生成建议」的触发（当前应为同步调用 recommendation 生成 API 的 mutation）。改为 `useTaskCenter().enqueueRecommendation(portfolioId, '调仓建议 · ' + name)`，存 `taskId`。
- `task = getTask(taskId)`；运行中显示「生成中…」；`task.status==='succeeded'` 时 `queryClient.invalidateQueries` 刷新该组合的 recommendation 列表查询键（用现有列表查询的 key）。

> 该组件具体结构以现有代码为准：保留列表展示逻辑，仅把「生成」从同步 mutation 换成入队 + 监听 task 完成后失效列表查询。完成 toast 由 Provider 统一弹出。

- [ ] **Step 2: 更新并运行该组件测试**

Run: `cd frontend && npx vitest run src/components/RecommendationTab.test.tsx`
Expected: PASS（若旧测试断言同步行为，改为：点击后调用 `enqueueRecommendation`——可通过传入的 mock context 验证）。

- [ ] **Step 3: Commit**

```bash
git add frontend/src/components/RecommendationTab.tsx frontend/src/components/RecommendationTab.test.tsx
git commit -m "feat(frontend): recommendation generation enqueues a background task"
```

### Task F4: 删除旧 SSE 客户端

**Files:**
- Delete: `frontend/src/lib/analyze-stream.ts`
- Delete: `frontend/src/lib/analyze-stream.test.ts`

- [ ] **Step 1: 确认无引用**

Run: `cd frontend && grep -rn "analyze-stream\|analyzePortfolioStream\|analyzePortfolioByIdStream" src`
Expected: 无输出（F1/F2 已移除引用）。

- [ ] **Step 2: 删除文件**

```bash
git rm frontend/src/lib/analyze-stream.ts frontend/src/lib/analyze-stream.test.ts
```

- [ ] **Step 3: 全量前端校验**

Run: `cd frontend && npx tsc -b --noEmit && npx vitest run && npx eslint .`
Expected: 全部通过。

- [ ] **Step 4: Commit**

```bash
git add -A frontend/
git commit -m "chore(frontend): remove superseded analyze-stream client"
```

---

## 收尾验证

- [ ] **后端全量测试**

Run: `cd backend && go build ./... && go vet ./... && go test ./...`
Expected: 全部 PASS。

- [ ] **前端全量校验**

Run: `cd frontend && npx tsc -b --noEmit && npx vitest run && npx eslint . && npm run build`
Expected: 全部通过。

- [ ] **端到端手测（可选，照 README `./start.sh`）**

1. 配好 AI（代理开启）。
2. 触发组合分析 → 立即离开页面 → 右下角任务管理器显示「进行中」并有阶段进度 → 完成弹 toast + 通知中心多一条 → 点任务卡跳 run 详情。
3. 同时触发第 3 个任务 → 显示「排队中」。
4. 运行中点「取消」→ 变「已取消」。失败任务点「重试」→ 新任务跑起。
5. 快速分析完成后点任务卡 → `/runs/:runId` 正常展示报告。

---

## Self-Review 记录

- **Spec 覆盖**：传输(全局 SSE, C3/D3)、纯内存注册表(A3)、并发上限 2(A3)、取消/重试/清除/通知(A4/A5/A6/C5)、快速分析空组合持久化(B1-B3)、删旧 /stream(C4/F4)、Provider 而非 RTK(D3)、成功也发通知(C5 OnTerminal)——均有对应任务。
- **占位符**：无 TBD/TODO；每个代码步给出完整代码或精确改造点。
- **类型一致**：`Registry`/`Spec`/`TaskView`/`Executors` 跨任务命名一致；前端 `Task` 字段与后端 `TaskView` JSON tag 一致；`enqueue*`/`cancel`/`retry`/`clear`/`clearFinished` 在 api、context、provider、组件间一致。
