package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// --- fakes ---

type fakeScheduleRepo struct {
	store   map[string]domain.ScheduledJob
	counter int
	marked  map[string]bool
}

func newFakeScheduleRepo() *fakeScheduleRepo {
	return &fakeScheduleRepo{store: map[string]domain.ScheduledJob{}, marked: map[string]bool{}}
}
func (f *fakeScheduleRepo) Create(_ context.Context, job domain.ScheduledJob) (string, error) {
	f.counter++
	id := "s" + string(rune('0'+f.counter))
	job.ID = id
	f.store[id] = job
	return id, nil
}
func (f *fakeScheduleRepo) Get(_ context.Context, _ string, id string) (domain.ScheduledJob, error) {
	j, ok := f.store[id]
	if !ok {
		return domain.ScheduledJob{}, ErrScheduleNotFound
	}
	return j, nil
}
func (f *fakeScheduleRepo) GetForExecution(_ context.Context, id string) (domain.ScheduledJob, error) {
	j, ok := f.store[id]
	if !ok {
		return domain.ScheduledJob{}, ErrScheduleNotFound
	}
	return j, nil
}
func (f *fakeScheduleRepo) List(_ context.Context, _ string) ([]domain.ScheduledJob, error) {
	out := make([]domain.ScheduledJob, 0, len(f.store))
	for _, j := range f.store {
		out = append(out, j)
	}
	return out, nil
}
func (f *fakeScheduleRepo) LoadAllEnabled(_ context.Context) ([]domain.ScheduledJob, error) {
	out := []domain.ScheduledJob{}
	for _, j := range f.store {
		if j.Enabled {
			out = append(out, j)
		}
	}
	return out, nil
}
func (f *fakeScheduleRepo) Update(_ context.Context, _ string, job domain.ScheduledJob) error {
	if _, ok := f.store[job.ID]; !ok {
		return ErrScheduleNotFound
	}
	f.store[job.ID] = job
	return nil
}
func (f *fakeScheduleRepo) SetEnabled(_ context.Context, _ string, id string, enabled bool) error {
	j, ok := f.store[id]
	if !ok {
		return ErrScheduleNotFound
	}
	j.Enabled = enabled
	f.store[id] = j
	return nil
}
func (f *fakeScheduleRepo) MarkRan(_ context.Context, id string, _, _ int64) error {
	f.marked[id] = true
	return nil
}
func (f *fakeScheduleRepo) Delete(_ context.Context, _ string, id string) error {
	if _, ok := f.store[id]; !ok {
		return ErrScheduleNotFound
	}
	delete(f.store, id)
	return nil
}

type fakeJobRunRepo struct {
	created  []string
	finished map[string]domain.JobRunStatus
	logs     map[string]string
	counter  int
}

func newFakeJobRunRepo() *fakeJobRunRepo {
	return &fakeJobRunRepo{finished: map[string]domain.JobRunStatus{}, logs: map[string]string{}}
}
func (f *fakeJobRunRepo) Create(_ context.Context, jobID string) (string, error) {
	f.counter++
	id := "jr" + string(rune('0'+f.counter))
	f.created = append(f.created, id)
	return id, nil
}
func (f *fakeJobRunRepo) Finish(_ context.Context, id string, status domain.JobRunStatus, log string) error {
	f.finished[id] = status
	f.logs[id] = log
	return nil
}

type fakeCron struct {
	scheduled   map[string]string // id -> expr
	unscheduled []string
	validateErr error
}

func newFakeCron() *fakeCron { return &fakeCron{scheduled: map[string]string{}} }
func (f *fakeCron) Schedule(id, expr string, _ func()) error {
	f.scheduled[id] = expr
	return nil
}
func (f *fakeCron) Unschedule(id string)                { f.unscheduled = append(f.unscheduled, id) }
func (f *fakeCron) Validate(_ string) error             { return f.validateErr }
func (f *fakeCron) NextRun(_ string) (time.Time, error) { return time.Unix(1717203600, 0), nil }

func newScheduleServiceForTest() (*ScheduleService, *fakeScheduleRepo, *fakeJobRunRepo, *fakeCron) {
	sched := newFakeScheduleRepo()
	runs := newFakeJobRunRepo()
	cronm := newFakeCron()
	svc := NewScheduleService(ScheduleServiceArgs{Schedules: sched, JobRuns: runs, Cron: cronm})
	return svc, sched, runs, cronm
}

func TestScheduleService_RunNowRunsEvenWhenDisabled(t *testing.T) {
	svc, sched, runs, _ := newScheduleServiceForTest()
	ctx := context.Background()
	ran := 0
	svc.RegisterHandler(domain.JobKindRunPortfolioAnalysis, func(_ context.Context, _ domain.ScheduledJob) (string, error) {
		ran++
		return "分析完成，运行 r1", nil
	})
	id, err := svc.Create(ctx, testUserID, CreateScheduleCommand{
		Name: "夜间分析", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "0 2 * * *", Enabled: false,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := svc.RunNow(ctx, testUserID, id); err != nil {
		t.Fatalf("RunNow: %v", err)
	}
	if ran != 1 {
		t.Fatalf("expected the handler to run once, ran=%d", ran)
	}
	if len(runs.created) != 1 || runs.finished[runs.created[0]] != domain.JobRunStatusCompleted {
		t.Fatalf("expected one completed job run, got %+v", runs)
	}
	if !sched.marked[id] {
		t.Fatalf("expected the run to update last/next run timestamps")
	}
}

func TestScheduleService_RunNowUnknownJob(t *testing.T) {
	svc, _, runs, _ := newScheduleServiceForTest()
	if err := svc.RunNow(context.Background(), testUserID, "nope"); err == nil {
		t.Fatal("expected an error for an unknown job")
	}
	if len(runs.created) != 0 {
		t.Fatalf("expected no job run to be recorded, got %d", len(runs.created))
	}
}

func TestScheduleService_RunNowRecordsMissingHandlerAsFailedRun(t *testing.T) {
	svc, _, runs, _ := newScheduleServiceForTest()
	ctx := context.Background()
	id, err := svc.Create(ctx, testUserID, CreateScheduleCommand{
		Name: "无处理器", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "0 2 * * *",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := svc.RunNow(ctx, testUserID, id); err != nil {
		t.Fatalf("RunNow: %v", err)
	}
	if len(runs.created) != 1 || runs.finished[runs.created[0]] != domain.JobRunStatusFailed {
		t.Fatalf("expected one failed job run, got %+v", runs)
	}
}

func TestScheduleService_CreateValidatesAndSchedules(t *testing.T) {
	svc, _, _, cronm := newScheduleServiceForTest()
	ctx := context.Background()

	// blank name rejected
	if _, err := svc.Create(ctx, testUserID, CreateScheduleCommand{Name: "", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *"}); err == nil {
		t.Fatal("expected blank-name error")
	}
	// bad kind rejected
	if _, err := svc.Create(ctx, testUserID, CreateScheduleCommand{Name: "x", Kind: "bogus", CronExpr: "* * * * *"}); err == nil {
		t.Fatal("expected bad-kind error")
	}
	// bad cron rejected
	cronm.validateErr = errors.New("bad cron")
	if _, err := svc.Create(ctx, testUserID, CreateScheduleCommand{Name: "x", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "nope"}); err == nil {
		t.Fatal("expected bad-cron error")
	}
	cronm.validateErr = nil

	id, err := svc.Create(ctx, testUserID, CreateScheduleCommand{
		Name: "daily", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "0 16 * * *",
		Payload: json.RawMessage(`{"portfolio_id":"p1"}`), Enabled: true,
	})
	if err != nil {
		t.Fatalf("Create valid: %v", err)
	}
	// enabled job is registered with cron
	if cronm.scheduled[id] != "0 16 * * *" {
		t.Fatalf("expected cron scheduled for %s, got %v", id, cronm.scheduled)
	}
}

func TestScheduleService_CreateDisabledDoesNotSchedule(t *testing.T) {
	svc, _, _, cronm := newScheduleServiceForTest()
	id, err := svc.Create(context.Background(), testUserID, CreateScheduleCommand{
		Name: "off", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: false,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, ok := cronm.scheduled[id]; ok {
		t.Fatal("disabled job must not be scheduled in cron")
	}
}

func TestScheduleService_EnableDisableSyncsCron(t *testing.T) {
	svc, _, _, cronm := newScheduleServiceForTest()
	ctx := context.Background()
	id, _ := svc.Create(ctx, testUserID, CreateScheduleCommand{Name: "j", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: false})

	if err := svc.Enable(ctx, testUserID, id); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if _, ok := cronm.scheduled[id]; !ok {
		t.Fatal("enable should schedule the job")
	}
	if err := svc.Disable(ctx, testUserID, id); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if len(cronm.unscheduled) == 0 || cronm.unscheduled[len(cronm.unscheduled)-1] != id {
		t.Fatalf("disable should unschedule the job, got %v", cronm.unscheduled)
	}
}

func TestScheduleService_DeleteUnschedules(t *testing.T) {
	svc, _, _, cronm := newScheduleServiceForTest()
	ctx := context.Background()
	id, _ := svc.Create(ctx, testUserID, CreateScheduleCommand{Name: "j", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: true})
	if err := svc.Delete(ctx, testUserID, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	found := false
	for _, u := range cronm.unscheduled {
		if u == id {
			found = true
		}
	}
	if !found {
		t.Fatalf("delete should unschedule, got %v", cronm.unscheduled)
	}
}

func TestScheduleService_ExecuteJobDispatchesHandler(t *testing.T) {
	svc, _, runs, _ := newScheduleServiceForTest()
	ctx := context.Background()
	id, _ := svc.Create(ctx, testUserID, CreateScheduleCommand{
		Name: "j", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *",
		Payload: json.RawMessage(`{"portfolio_id":"p1"}`), Enabled: true,
	})

	var gotJob domain.ScheduledJob
	svc.RegisterHandler(domain.JobKindRunPortfolioAnalysis, func(_ context.Context, job domain.ScheduledJob) (string, error) {
		gotJob = job
		return "", nil
	})

	svc.executeJob(ctx, id)

	if gotJob.ID != id {
		t.Fatalf("handler did not receive the job, got %+v", gotJob)
	}
	if len(runs.created) != 1 {
		t.Fatalf("expected 1 job_run created, got %d", len(runs.created))
	}
	if runs.finished[runs.created[0]] != domain.JobRunStatusCompleted {
		t.Fatalf("expected job_run completed, got %v", runs.finished)
	}
}

func TestScheduleService_ExecuteJobHandlerErrorMarksFailed(t *testing.T) {
	svc, _, runs, _ := newScheduleServiceForTest()
	ctx := context.Background()
	id, _ := svc.Create(ctx, testUserID, CreateScheduleCommand{
		Name: "j", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: true,
	})
	svc.RegisterHandler(domain.JobKindRunPortfolioAnalysis, func(_ context.Context, _ domain.ScheduledJob) (string, error) {
		return "", errors.New("handler boom")
	})

	svc.executeJob(ctx, id)

	if runs.finished[runs.created[0]] != domain.JobRunStatusFailed {
		t.Fatalf("expected job_run failed, got %v", runs.finished)
	}
}

func TestScheduleService_ExecuteJobNoHandlerMarksFailed(t *testing.T) {
	svc, _, runs, _ := newScheduleServiceForTest()
	ctx := context.Background()
	id, _ := svc.Create(ctx, testUserID, CreateScheduleCommand{
		Name: "j", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: true,
	})
	// Intentionally register NO handler for the kind.

	svc.executeJob(ctx, id)

	if len(runs.created) != 1 {
		t.Fatalf("expected 1 job_run created, got %d", len(runs.created))
	}
	if runs.finished[runs.created[0]] != domain.JobRunStatusFailed {
		t.Fatalf("expected job_run failed when no handler registered, got %v", runs.finished)
	}
}

func TestScheduleService_ExecuteJobSkipsDisabled(t *testing.T) {
	svc, _, runs, _ := newScheduleServiceForTest()
	ctx := context.Background()
	id, _ := svc.Create(ctx, testUserID, CreateScheduleCommand{Name: "j", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: false})
	svc.RegisterHandler(domain.JobKindRunPortfolioAnalysis, func(_ context.Context, _ domain.ScheduledJob) (string, error) { return "", nil })

	svc.executeJob(ctx, id)

	if len(runs.created) != 0 {
		t.Fatalf("expected no job_run for disabled job, got %d", len(runs.created))
	}
}

func TestScheduleService_LoadAllSchedulesEnabled(t *testing.T) {
	svc, _, _, cronm := newScheduleServiceForTest()
	ctx := context.Background()
	idOn, _ := svc.Create(ctx, testUserID, CreateScheduleCommand{Name: "on", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "* * * * *", Enabled: true})
	// Clear what Create scheduled, to prove LoadAll re-schedules.
	cronm.scheduled = map[string]string{}

	if err := svc.LoadAll(ctx); err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if _, ok := cronm.scheduled[idOn]; !ok {
		t.Fatalf("LoadAll should schedule enabled job %s, got %v", idOn, cronm.scheduled)
	}
}

func TestScheduleService_PanickingHandlerFailsTheRunNotTheProcess(t *testing.T) {
	// robfig/cron runs jobs on its own goroutine with an empty wrapper chain, so
	// an unrecovered panic in a handler would take the backend down.
	svc, _, runs, _ := newScheduleServiceForTest()
	ctx := context.Background()
	svc.RegisterHandler(domain.JobKindRunPortfolioAnalysis, func(_ context.Context, _ domain.ScheduledJob) (string, error) {
		panic("handler blew up")
	})
	id, err := svc.Create(ctx, testUserID, CreateScheduleCommand{
		Name: "会炸的任务", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "0 2 * * *",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := svc.RunNow(ctx, testUserID, id); err != nil {
		t.Fatalf("RunNow: %v", err)
	}
	if len(runs.created) != 1 || runs.finished[runs.created[0]] != domain.JobRunStatusFailed {
		t.Fatalf("expected the run recorded as failed, got %+v", runs)
	}
	if !strings.Contains(runs.logs[runs.created[0]], "handler blew up") {
		t.Fatalf("expected the panic value in the run log, got %q", runs.logs[runs.created[0]])
	}
}

func TestScheduleService_RunLogCarriesTheHandlerSummary(t *testing.T) {
	// "ok" tells the reader nothing; a run should say what it produced.
	svc, _, runs, _ := newScheduleServiceForTest()
	ctx := context.Background()
	svc.RegisterHandler(domain.JobKindGenerateReport, func(_ context.Context, _ domain.ScheduledJob) (string, error) {
		return "已生成报表，运行 rr-7", nil
	})
	id, err := svc.Create(ctx, testUserID, CreateScheduleCommand{
		Name: "周报", Kind: domain.JobKindGenerateReport, CronExpr: "0 9 * * 1",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := svc.RunNow(ctx, testUserID, id); err != nil {
		t.Fatalf("RunNow: %v", err)
	}
	if got := runs.logs[runs.created[0]]; got != "已生成报表，运行 rr-7" {
		t.Fatalf("summary not recorded, got %q", got)
	}
}

func TestScheduleService_RunLogFallsBackToOK(t *testing.T) {
	svc, _, runs, _ := newScheduleServiceForTest()
	ctx := context.Background()
	svc.RegisterHandler(domain.JobKindEvaluateAlerts, func(_ context.Context, _ domain.ScheduledJob) (string, error) {
		return "   ", nil
	})
	id, _ := svc.Create(ctx, testUserID, CreateScheduleCommand{
		Name: "告警检查", Kind: domain.JobKindEvaluateAlerts, CronExpr: "0 9 * * 1",
	})
	_ = svc.RunNow(ctx, testUserID, id)
	if got := runs.logs[runs.created[0]]; got != "ok" {
		t.Fatalf("expected the ok fallback, got %q", got)
	}
}

// Deleting a portfolio cascades its alert rules away but leaves any schedule
// that targets it enabled, so it fails on every tick forever with "not found".
func TestRunJobDisablesAScheduleWhoseTargetIsGone(t *testing.T) {
	svc, schedules, runs, _ := newScheduleServiceForTest()
	ctx := context.Background()
	id, err := svc.Create(ctx, testUserID, CreateScheduleCommand{
		Name: "评估", Kind: domain.JobKindEvaluateAlerts, CronExpr: "0 16 * * *",
		Payload: []byte(`{"portfolio_id":"gone"}`), Enabled: true,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	svc.RegisterHandler(domain.JobKindEvaluateAlerts, func(context.Context, domain.ScheduledJob) (string, error) {
		return "", fmt.Errorf("%w: 组合 gone", ErrJobTargetGone)
	})

	if err := svc.RunNow(ctx, testUserID, id); err != nil {
		t.Fatalf("RunNow: %v", err)
	}

	job, err := schedules.Get(ctx, testUserID, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if job.Enabled {
		t.Fatal("a job whose target is gone should be disabled, not left to fail forever")
	}
	var logged string
	for _, text := range runs.logs {
		logged += text
	}
	if !strings.Contains(logged, "已自动停用") {
		t.Fatalf("the run log should explain the shutdown, got %q", logged)
	}
	if strings.Contains(logged, ErrJobTargetGone.Error()) {
		t.Fatalf("the run log should not carry the sentinel's English text: %q", logged)
	}
}

func TestRunJobLeavesAScheduleEnabledForAnOrdinaryFailure(t *testing.T) {
	svc, schedules, _, _ := newScheduleServiceForTest()
	ctx := context.Background()
	id, _ := svc.Create(ctx, testUserID, CreateScheduleCommand{
		Name: "评估", Kind: domain.JobKindEvaluateAlerts, CronExpr: "0 16 * * *",
		Payload: []byte(`{"portfolio_id":"p1"}`), Enabled: true,
	})
	svc.RegisterHandler(domain.JobKindEvaluateAlerts, func(context.Context, domain.ScheduledJob) (string, error) {
		return "", errors.New("upstream timeout")
	})

	if err := svc.RunNow(ctx, testUserID, id); err != nil {
		t.Fatalf("RunNow: %v", err)
	}
	job, _ := schedules.Get(ctx, testUserID, id)
	if !job.Enabled {
		t.Fatal("a transient failure must not disable the schedule")
	}
}

type recordingDispatcher struct{ sent []domain.Notification }

func (d *recordingDispatcher) Dispatch(_ context.Context, _ string, n domain.Notification, _ []string) (string, error) {
	d.sent = append(d.sent, n)
	return "n1", nil
}

func TestRetiringAScheduleTellsTheUser(t *testing.T) {
	sched := newFakeScheduleRepo()
	runs := newFakeJobRunRepo()
	disp := &recordingDispatcher{}
	svc := NewScheduleService(ScheduleServiceArgs{
		Schedules: sched, JobRuns: runs, Cron: newFakeCron(), Notifications: disp,
	})
	ctx := context.Background()
	id, err := svc.Create(ctx, testUserID, CreateScheduleCommand{
		Name: "每周报表", Kind: domain.JobKindGenerateReport, CronExpr: "0 9 * * 1", Enabled: true,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	svc.RegisterHandler(domain.JobKindGenerateReport, func(context.Context, domain.ScheduledJob) (string, error) {
		return "", fmt.Errorf("%w：模板已删除", ErrJobTargetGone)
	})

	if err := svc.RunNow(ctx, testUserID, id); err != nil {
		t.Fatalf("RunNow: %v", err)
	}

	if len(disp.sent) != 1 {
		t.Fatalf("expected one notification, got %d — a job going quiet must not be silent", len(disp.sent))
	}
	n := disp.sent[0]
	if !strings.Contains(n.Title, "每周报表") {
		t.Fatalf("the notification should name the job, got %q", n.Title)
	}
	if !strings.Contains(n.BodyMD, "模板已删除") {
		t.Fatalf("the notification should carry the reason, got %q", n.BodyMD)
	}
	// The sentinel's own English text is an implementation detail.
	if strings.Contains(n.BodyMD, ErrJobTargetGone.Error()) || strings.Contains(n.Title, ErrJobTargetGone.Error()) {
		t.Fatalf("the sentinel text leaked into the notification: %q / %q", n.Title, n.BodyMD)
	}
}

func TestRetiringAScheduleWorksWithoutADispatcher(t *testing.T) {
	svc, schedules, _, _ := newScheduleServiceForTest() // no Notifications wired
	ctx := context.Background()
	id, _ := svc.Create(ctx, testUserID, CreateScheduleCommand{
		Name: "j", Kind: domain.JobKindGenerateReport, CronExpr: "0 9 * * 1", Enabled: true,
	})
	svc.RegisterHandler(domain.JobKindGenerateReport, func(context.Context, domain.ScheduledJob) (string, error) {
		return "", ErrJobTargetGone
	})
	if err := svc.RunNow(ctx, testUserID, id); err != nil {
		t.Fatalf("RunNow: %v", err)
	}
	if job, _ := schedules.Get(ctx, testUserID, id); job.Enabled {
		t.Fatal("the job should still be disabled when no dispatcher is configured")
	}
}
