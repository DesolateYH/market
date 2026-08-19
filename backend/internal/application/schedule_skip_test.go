package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type fakeBookGetter struct {
	book domain.Portfolio
	err  error
}

func (f fakeBookGetter) Get(context.Context, string, string) (domain.Portfolio, error) {
	return f.book, f.err
}

// Archiving drops a book out of the hourly sweeps, but a schedule runs off cron
// instead — so an archived book kept paying for an AI analysis every morning.
func TestSkipIfArchivedStopsAJobOnARetiredBook(t *testing.T) {
	at := time.Unix(1700000000, 0).UTC()
	err := SkipIfArchived(context.Background(), fakeBookGetter{
		book: domain.Portfolio{Name: "老组合", ArchivedAt: &at},
	}, "u1", "p1")

	if !errors.Is(err, ErrJobSkipped) {
		t.Fatalf("err = %v, want ErrJobSkipped", err)
	}
	// The reason lands in the run log, where the book's name is the only thing
	// that identifies which schedule stopped.
	if !strings.Contains(err.Error(), "老组合") {
		t.Fatalf("the reason does not name the book: %v", err)
	}
}

func TestSkipIfArchivedLetsALiveBookThrough(t *testing.T) {
	if err := SkipIfArchived(context.Background(), fakeBookGetter{book: domain.Portfolio{Name: "在用"}}, "u1", "p1"); err != nil {
		t.Fatalf("a live book must run: %v", err)
	}
}

// A transient read failure must not cancel the job: it should run and fail on its
// own terms, where the error is visible, rather than being quietly skipped.
func TestSkipIfArchivedDoesNotSkipOnAReadFailure(t *testing.T) {
	if err := SkipIfArchived(context.Background(), fakeBookGetter{err: errors.New("db down")}, "u1", "p1"); err != nil {
		t.Fatalf("a read failure is not a skip: %v", err)
	}
}

// The run has to be recorded as skipped rather than completed (nothing ran) or
// failed (nothing is wrong), and the schedule has to stay on: un-archiving must
// bring the job straight back without the user hunting for a switch they never
// touched.
func TestRunJobRecordsASkipWithoutDisablingTheSchedule(t *testing.T) {
	svc, schedules, runs, _ := newScheduleServiceForTest()
	ctx := context.Background()
	id, err := svc.Create(ctx, testUserID, CreateScheduleCommand{
		Name: "每日分析", Kind: domain.JobKindRunPortfolioAnalysis, CronExpr: "0 9 * * *",
		Payload: []byte(`{"portfolio_id":"p1"}`), Enabled: true,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	svc.RegisterHandler(domain.JobKindRunPortfolioAnalysis, func(context.Context, domain.ScheduledJob) (string, error) {
		return "", fmt.Errorf("%w：组合「老组合」已归档，取消归档后会自动恢复", ErrJobSkipped)
	})

	if err := svc.RunNow(ctx, testUserID, id); err != nil {
		t.Fatalf("RunNow: %v", err)
	}

	job, err := schedules.Get(ctx, testUserID, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !job.Enabled {
		t.Fatal("a reversible skip must leave the schedule on — un-archiving has to bring it straight back")
	}
	var logged string
	for _, text := range runs.logs {
		logged += text
	}
	if !strings.Contains(logged, "已归档") {
		t.Fatalf("the run log should say why nothing ran, got %q", logged)
	}
	if !strings.Contains(logged, "自动恢复") {
		t.Fatalf("the run log should say the condition is reversible, got %q", logged)
	}
}
