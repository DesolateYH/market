package application

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// countingResolver lets a test observe how many lookups run at once.
type countingResolver struct{ onResolve func(code string) string }

func (r countingResolver) ResolveName(_ context.Context, code string) (string, error) {
	return r.onResolve(code), nil
}

type fakeNameResolver struct {
	names map[string]string
	err   error
}

func (f fakeNameResolver) ResolveName(_ context.Context, code string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.names[code], nil
}

func TestFillMissingHoldingNames_FillsEmptyKeepsExisting(t *testing.T) {
	resolver := fakeNameResolver{names: map[string]string{"600519": "贵州茅台", "AAPL": "苹果"}}
	in := []domain.Holding{
		{Code: "600519", Amount: 1, Name: ""},
		{Code: "AAPL", Amount: 1, Name: "我的苹果"}, // user edited, must be kept
	}
	out := fillMissingHoldingNames(context.Background(), resolver, in)
	if out[0].Name != "贵州茅台" {
		t.Fatalf("expected filled 贵州茅台, got %q", out[0].Name)
	}
	if out[1].Name != "我的苹果" {
		t.Fatalf("expected existing name kept, got %q", out[1].Name)
	}
}

func TestFillMissingHoldingNames_ResolverErrorDoesNotBlock(t *testing.T) {
	resolver := fakeNameResolver{err: errors.New("boom")}
	in := []domain.Holding{{Code: "600519", Amount: 1, Name: ""}}
	out := fillMissingHoldingNames(context.Background(), resolver, in)
	if out[0].Name != "" {
		t.Fatalf("expected name left empty on resolver error, got %q", out[0].Name)
	}
}

func TestFillMissingHoldingNames_NilResolverNoop(t *testing.T) {
	in := []domain.Holding{{Code: "600519", Amount: 1, Name: ""}}
	out := fillMissingHoldingNames(context.Background(), nil, in)
	if out[0].Name != "" {
		t.Fatalf("expected no-op for nil resolver, got %q", out[0].Name)
	}
}

// The fan-out was one goroutine and one HTTPS request per unnamed holding, with
// the holding count coming straight off the request body. A 200-line import
// therefore hit EastMoney with 200 simultaneous requests — which rate-limits
// them, so every name comes back empty — and /backup/restore multiplied that by
// the number of portfolios in the file.
func TestFillMissingHoldingNamesBoundsConcurrency(t *testing.T) {
	var mu sync.Mutex
	inFlight, peak := 0, 0
	resolver := countingResolver{onResolve: func(code string) string {
		mu.Lock()
		inFlight++
		if inFlight > peak {
			peak = inFlight
		}
		mu.Unlock()
		time.Sleep(2 * time.Millisecond)
		mu.Lock()
		inFlight--
		mu.Unlock()
		return "名称-" + code
	}}

	holdings := make([]domain.Holding, 50)
	for i := range holdings {
		holdings[i] = domain.Holding{Code: fmt.Sprintf("CODE%02d", i), Amount: 1}
	}

	out := fillMissingHoldingNames(context.Background(), resolver, holdings)

	if peak > nameResolveConcurrency {
		t.Fatalf("peak concurrency %d, want at most %d", peak, nameResolveConcurrency)
	}
	for _, h := range out {
		if h.Name == "" {
			t.Fatalf("every name should still be resolved: %+v", h)
		}
	}
}
