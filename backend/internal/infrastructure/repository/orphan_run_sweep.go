package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
)

// orphanRunReason is what the swept rows say about themselves. It names the
// restart rather than guessing at a cause: whatever killed the run took its
// error message with it, and inventing one would be worse than saying so.
const orphanRunReason = "任务未能正常结束（服务已重启），本次运行的失败原因没有留下"

// runTables is every table that carries a 'running' state, with the column its
// reason goes in.
//
// The list is the whole correctness of this sweep, and a missing entry is
// invisible until a restart lands mid-run months later — report_run and job_run
// were missed exactly that way. A test checks it against the schema for that
// reason.
var runTables = []struct {
	table string
	// reasonColumn is where the swept row explains itself. job_run has no
	// error_message; it keeps its reason in `log`, which is what the schedule
	// detail page reads.
	reasonColumn string
}{
	{"analysis_run", "error_message"},
	{"recommendation_run", "error_message"},
	{"industry_recommendation_run", "error_message"},
	{"report_run", "error_message"},
	{"job_run", "log"},
}

// SweepOrphanRuns marks every row still 'running' as failed at boot.
//
// A run is executed by an in-process worker, so nothing can still be running
// across a restart — a row in that state is a row whose owner is gone. Left
// alone it spins on the page forever, which is what happened to the rebalance
// cancelled on 2026-08-12: its cleanup write was issued on the context that had
// just been cancelled and never landed.
//
// The detached cleanup context fixes that leak at the source; this heals the
// rows it already left behind, and anything a crash or a kill -9 leaves in
// future, which no amount of care in the request path can prevent.
func SweepOrphanRuns(ctx context.Context, db *sqlx.DB) (int64, error) {
	now := time.Now().Unix()
	var total int64
	for _, target := range runTables {
		// Table and column names come from the list above, never from input.
		res, err := db.ExecContext(ctx, fmt.Sprintf(
			`UPDATE %s SET status = 'failed', completed_at = ?, %s = ?
			 WHERE status = 'running'`, target.table, target.reasonColumn), now, orphanRunReason)
		if err != nil {
			return total, fmt.Errorf("sweep orphan runs in %s: %w", target.table, err)
		}
		affected, _ := res.RowsAffected()
		total += affected
	}
	return total, nil
}
