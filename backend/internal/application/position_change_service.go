package application

import (
	"context"
	"fmt"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

// PositionChangeSnapshots reads a book's daily value snapshots, oldest first
// (repository.PortfolioSnapshotRepository).
type PositionChangeSnapshots interface {
	ListSince(ctx context.Context, userID, portfolioID string, sinceUnix int64) ([]repository.PortfolioSnapshot, error)
}

// PositionChangesView is the diff plus what to say when there is no diff to make.
//
// Note is the difference between "nothing moved" and "there is not enough history
// to tell", which look identical in an empty change list and mean opposite things.
type PositionChangesView struct {
	domain.PositionChanges
	Note string `json:"note,omitempty"`
	// SnapshotCount is how many observations the window actually held.
	SnapshotCount int `json:"snapshot_count"`
}

type PositionChangeService struct {
	snapshots PositionChangeSnapshots
	now       func() time.Time
}

func NewPositionChangeService(snapshots PositionChangeSnapshots) *PositionChangeService {
	return &PositionChangeService{snapshots: snapshots, now: time.Now}
}

// Changes reports what moved in a book over the window.
//
// The endpoints are the oldest and newest observation inside the window, not the
// window's own bounds: a book with four days of history asked about the last
// ninety compares those four days, and says so through the dates it returns.
func (s *PositionChangeService) Changes(ctx context.Context, userID, portfolioID, rng string) (PositionChangesView, error) {
	snaps, err := s.snapshots.ListSince(ctx, userID, portfolioID, rangeToSince(rng, s.now()))
	if err != nil {
		return PositionChangesView{}, fmt.Errorf("position changes: %w", err)
	}
	view := PositionChangesView{SnapshotCount: len(snaps)}
	view.Changes = []domain.PositionChange{}

	// One observation cannot be compared with itself, and zero is a book that has
	// never been snapshotted. Both would otherwise render as "no changes", which
	// is the one thing they do not mean.
	if len(snaps) < 2 {
		view.Note = "这段时间内只有不到两天的市值记录，无法比较。市值每个交易日会自动记录一次，攒够两天就能看出变动。"
		return view, nil
	}

	oldest, newest := snaps[0], snaps[len(snaps)-1]
	view.PositionChanges = domain.DiffPositions(oldest.Holdings, newest.Holdings, oldest.TradeDate, newest.TradeDate)
	return view, nil
}
