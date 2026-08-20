package application

import (
	"context"
	"log"

	"market-backend/internal/infrastructure/repository"
)

// TodaySnapshotRecorder re-records one book's value for today
// (application.PortfolioSnapshotService). Optional everywhere it is used.
type TodaySnapshotRecorder interface {
	RecordPortfolio(ctx context.Context, userID, portfolioID string) (repository.PortfolioSnapshot, error)
}

// refreshTodaySnapshot brings today's recorded value back in line with the holdings.
//
// The daily sweep runs on a timer, so a book edited at 14:00 kept the value the
// morning pass recorded until the next day: the asset trend and the performance curve
// showed one number while the holdings table showed another, with nothing saying the
// two were from different moments. The snapshot upserts on (account, book, trade
// date), so re-recording overwrites today rather than adding a second point.
//
// Best-effort by design. The holdings are already written and correct at this point,
// and tomorrow's sweep catches up on its own — failing the user's edit because a
// derived record could not be refreshed would be the wrong trade. Archived books are
// outside the sweep and so are skipped by RecordPortfolio itself, which is consistent
// with every other holdings figure.
func refreshTodaySnapshot(ctx context.Context, recorder TodaySnapshotRecorder, userID, portfolioID string) {
	if recorder == nil {
		return
	}
	if _, err := recorder.RecordPortfolio(ctx, userID, portfolioID); err != nil {
		log.Printf("snapshot refresh after edit (%s): %v", portfolioID, err)
	}
}
