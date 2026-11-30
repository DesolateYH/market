package application

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"market-backend/internal/domain"
)

type SevereMoveCandidateSource interface {
	SevereMoveCandidates(ctx context.Context) ([]domain.SevereMoveCandidate, error)
}

// DailyCloseSource reads daily closes by Sina symbol (sz002771, sz399107). The
// last bar is today's while the session is open.
type DailyCloseSource interface {
	DailyCloses(ctx context.Context, symbol string, bars int) ([]domain.IndexClose, error)
}

const (
	// severeMoveBars covers the ten-session window plus enough history to see a
	// trigger that restarted the count.
	severeMoveBars = 30
	// severeMoveBoardTTL: the board costs ~30 upstream reads, and a critical
	// price that is a minute old is still the same to the cent on most ticks.
	severeMoveBoardTTL  = time.Minute
	severeMoveFetchers  = 6
	severeMoveDayLayout = "2006-01-02"
)

// SevereMoveService builds the 卡异动看板.
type SevereMoveService struct {
	candidates SevereMoveCandidateSource
	closes     DailyCloseSource
	now        func() time.Time

	mu       sync.Mutex
	cached   *domain.SevereMoveBoard
	cachedAt time.Time
}

func NewSevereMoveService(candidates SevereMoveCandidateSource, closes DailyCloseSource) *SevereMoveService {
	return &SevereMoveService{candidates: candidates, closes: closes, now: time.Now}
}

// Board prices every candidate against 深证A指. A stock whose bars could not be
// read is named in Failed rather than dropped: missing is not the same as far
// from the line.
func (s *SevereMoveService) Board(ctx context.Context) (domain.SevereMoveBoard, error) {
	s.mu.Lock()
	if s.cached != nil && s.now().Sub(s.cachedAt) < severeMoveBoardTTL {
		board := *s.cached
		s.mu.Unlock()
		return board, nil
	}
	s.mu.Unlock()

	index, err := s.closes.DailyCloses(ctx, domain.SevereMoveIndexSymbol, severeMoveBars)
	if err != nil {
		return domain.SevereMoveBoard{}, fmt.Errorf("%s 日线: %w", domain.SevereMoveIndexName, err)
	}
	if len(index) < 2 {
		return domain.SevereMoveBoard{}, fmt.Errorf("%s 日线不足两根", domain.SevereMoveIndexName)
	}
	candidates, err := s.candidates.SevereMoveCandidates(ctx)
	if err != nil {
		return domain.SevereMoveBoard{}, err
	}

	last, prev := index[len(index)-1], index[len(index)-2]
	board := domain.SevereMoveBoard{
		AsOf:           last.Date.Format(severeMoveDayLayout),
		IndexName:      domain.SevereMoveIndexName,
		IndexClose:     last.Close,
		IndexChangePct: (last.Close/prev.Close - 1) * 100,
		Rows:           []domain.SevereMoveRow{},
		Failed:         []string{},
		Suspended:      []string{},
	}

	type result struct {
		row    domain.SevereMoveRow
		status int // 0 row, 1 failed, 2 suspended
	}
	results := make([]result, len(candidates))
	var wg sync.WaitGroup
	slots := make(chan struct{}, severeMoveFetchers)
	for i, candidate := range candidates {
		wg.Add(1)
		go func(i int, candidate domain.SevereMoveCandidate) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			results[i].row = domain.SevereMoveRow{Code: candidate.Code, Name: candidate.Name}
			bars, err := s.closes.DailyCloses(ctx, "sz"+candidate.Code, severeMoveBars)
			if err != nil {
				results[i].status = 1
				return
			}
			move, ok := domain.ComputeSevereMove(bars, index)
			if !ok {
				results[i].status = 1
				return
			}
			if move.Date != board.AsOf {
				results[i].status = 2
				return
			}
			results[i].row.SevereMove = move
			if n := len(bars); n >= 2 {
				results[i].row.ChangePct = (bars[n-1].Close/bars[n-2].Close - 1) * 100
			}
		}(i, candidate)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return domain.SevereMoveBoard{}, err
	}

	for _, r := range results {
		switch r.status {
		case 1:
			board.Failed = append(board.Failed, r.row.Name)
		case 2:
			board.Suspended = append(board.Suspended, r.row.Name)
		default:
			board.Rows = append(board.Rows, r.row)
		}
	}
	if len(board.Rows) == 0 && len(board.Failed) > 0 {
		return domain.SevereMoveBoard{}, fmt.Errorf("%d 只候选的日线都没取到", len(board.Failed))
	}
	sort.SliceStable(board.Rows, func(i, j int) bool {
		return board.Rows[i].DeviationPct > board.Rows[j].DeviationPct
	})

	s.mu.Lock()
	cached := board
	s.cached, s.cachedAt = &cached, s.now()
	s.mu.Unlock()
	return board, nil
}
