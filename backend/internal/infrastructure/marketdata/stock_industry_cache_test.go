package marketdata

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type countingIndustrySource struct {
	mu     sync.Mutex
	calls  map[string]int
	result map[string]domain.StockIndustry
	err    map[string]error
}

func newCountingIndustrySource() *countingIndustrySource {
	return &countingIndustrySource{
		calls:  map[string]int{},
		result: map[string]domain.StockIndustry{},
		err:    map[string]error{},
	}
}

func (s *countingIndustrySource) StockIndustry(_ context.Context, code string) (domain.StockIndustry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls[code]++
	if err, ok := s.err[code]; ok {
		return domain.StockIndustry{}, err
	}
	return s.result[code], nil
}

func (s *countingIndustrySource) count(code string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[code]
}

func TestCachingStockIndustryAsksUpstreamOnce(t *testing.T) {
	src := newCountingIndustrySource()
	src.result["600519"] = domain.StockIndustry{Code: "600519", Industry: "白酒Ⅱ"}
	cache := NewCachingStockIndustry(src, 0)

	for i := 0; i < 3; i++ {
		got, err := cache.StockIndustry(context.Background(), "600519")
		if err != nil || got.Industry != "白酒Ⅱ" {
			t.Fatalf("call %d: %+v %v", i, got, err)
		}
	}
	if n := src.count("600519"); n != 1 {
		t.Fatalf("upstream called %d times, want 1", n)
	}
}

// "This code has no industry" is a fact about the instrument, not a failure. An
// index ETF will not acquire one next week, and ETFs are exactly the codes a
// portfolio holds most of — re-asking about them on every render is the load the
// cache exists to stop.
func TestCachingStockIndustryRemembersThatACodeHasNoIndustry(t *testing.T) {
	src := newCountingIndustrySource()
	src.err["510300"] = fmt.Errorf("%w：510300", domain.ErrUnclassifiedCode)
	cache := NewCachingStockIndustry(src, 0)

	for i := 0; i < 3; i++ {
		_, err := cache.StockIndustry(context.Background(), "510300")
		if !errors.Is(err, domain.ErrUnclassifiedCode) {
			t.Fatalf("call %d: err = %v", i, err)
		}
	}
	if n := src.count("510300"); n != 1 {
		t.Fatalf("upstream called %d times, want 1", n)
	}
}

// A code that was briefly unreachable must not stay unclassified for a day.
func TestCachingStockIndustryRetriesAfterAFailure(t *testing.T) {
	src := newCountingIndustrySource()
	src.err["600519"] = errors.New("上游超时")
	cache := NewCachingStockIndustry(src, 0)

	if _, err := cache.StockIndustry(context.Background(), "600519"); err == nil {
		t.Fatal("expected the failure to surface")
	}
	delete(src.err, "600519")
	src.result["600519"] = domain.StockIndustry{Code: "600519", Industry: "白酒Ⅱ"}
	got, err := cache.StockIndustry(context.Background(), "600519")
	if err != nil || got.Industry != "白酒Ⅱ" {
		t.Fatalf("second call: %+v %v", got, err)
	}
}

// The batch face answers for every code it was given: one unreachable name is a
// gap in the mix, not a failure of it.
func TestStockIndustriesReportsAReasonPerCode(t *testing.T) {
	src := newCountingIndustrySource()
	src.result["600519"] = domain.StockIndustry{Code: "600519", Industry: "白酒Ⅱ"}
	src.err["510300"] = fmt.Errorf("%w：510300", domain.ErrUnclassifiedCode)
	cache := NewCachingStockIndustry(src, 0)

	got, reasons := cache.StockIndustries(context.Background(), []string{"600519", "510300"}, time.Second)
	if len(got) != 1 || got["600519"].Industry != "白酒Ⅱ" {
		t.Fatalf("industries = %+v", got)
	}
	if reasons["510300"] == "" {
		t.Fatalf("expected a reason for the unclassified code, got %+v", reasons)
	}
}
