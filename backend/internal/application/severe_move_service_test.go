package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type fakeSevereCandidates struct {
	list  []domain.SevereMoveCandidate
	calls int
}

func (f *fakeSevereCandidates) SevereMoveCandidates(context.Context) ([]domain.SevereMoveCandidate, error) {
	f.calls++
	return f.list, nil
}

type fakeSevereCloses map[string][]domain.IndexClose

func (f fakeSevereCloses) DailyCloses(_ context.Context, symbol string, _ int) ([]domain.IndexClose, error) {
	bars, ok := f[symbol]
	if !ok {
		return nil, errors.New("upstream down")
	}
	return bars, nil
}

func severeBars(start time.Time, closes ...float64) []domain.IndexClose {
	out := make([]domain.IndexClose, len(closes))
	for i, c := range closes {
		out[i] = domain.IndexClose{Date: start.AddDate(0, 0, i), Close: c}
	}
	return out
}

func TestSevereMoveBoardSortsNamesFailuresAndSuspensions(t *testing.T) {
	day := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	candidates := &fakeSevereCandidates{list: []domain.SevereMoveCandidate{
		{Code: "000001", Name: "慢的"}, {Code: "000002", Name: "快的"},
		{Code: "000003", Name: "没取到"}, {Code: "000004", Name: "停牌的"},
	}}
	closes := fakeSevereCloses{
		domain.SevereMoveIndexSymbol: severeBars(day, 100, 100, 110),
		"sz000001":                   severeBars(day, 10, 11, 12),
		"sz000002":                   severeBars(day, 10, 15, 21),
		"sz000004":                   severeBars(day, 10, 11),
	}
	service := NewSevereMoveService(candidates, closes)

	board, err := service.Board(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if board.AsOf != "2026-11-25" || board.IndexClose != 110 {
		t.Errorf("as of %s at %v", board.AsOf, board.IndexClose)
	}
	if len(board.Rows) != 2 || board.Rows[0].Name != "快的" || board.Rows[1].Name != "慢的" {
		t.Fatalf("rows = %+v", board.Rows)
	}
	// 21/10-1 = 110%, 指数 +10% → 偏离 100%，正好触发。
	if !board.Rows[0].Triggered || board.Rows[1].Triggered {
		t.Errorf("triggered flags wrong: %+v", board.Rows)
	}
	if len(board.Failed) != 1 || board.Failed[0] != "没取到" {
		t.Errorf("failed = %v", board.Failed)
	}
	if len(board.Suspended) != 1 || board.Suspended[0] != "停牌的" {
		t.Errorf("suspended = %v", board.Suspended)
	}

	// 一分钟内第二次不再打上游。
	if _, err := service.Board(context.Background()); err != nil {
		t.Fatal(err)
	}
	if candidates.calls != 1 {
		t.Errorf("candidates fetched %d times, want 1", candidates.calls)
	}
}

// 所有候选都没取到是一次失败，不是一张空看板。
func TestSevereMoveBoardAllFailedIsAnError(t *testing.T) {
	day := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	service := NewSevereMoveService(
		&fakeSevereCandidates{list: []domain.SevereMoveCandidate{{Code: "000001", Name: "甲"}}},
		fakeSevereCloses{domain.SevereMoveIndexSymbol: severeBars(day, 100, 101)},
	)
	if _, err := service.Board(context.Background()); err == nil {
		t.Fatal("expected an error")
	}
}
