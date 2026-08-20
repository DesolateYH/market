package httpapi

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

// roundTripStore stands in for both ends: Export reads from it, Restore writes
// back into it, so a field lost on either side shows up as a difference.
type roundTripStore struct {
	portfolios []domain.Portfolio
	watchlists []domain.Watchlist
	alerts     []domain.AlertRule
	trades     []domain.Trade

	gotPortfolios []application.CreatePortfolioCommand
	gotWatchlists []application.WatchlistCommand
	gotAlerts     []domain.AlertRule
	gotTrades     []application.TradeCommand
	gotTradeBooks []string
}

func (s *roundTripStore) List(_ context.Context, _ string) ([]domain.Portfolio, error) {
	return s.portfolios, nil
}
func (s *roundTripStore) ListWatchlists(_ context.Context, _ string) ([]domain.Watchlist, error) {
	return s.watchlists, nil
}
func (s *roundTripStore) ListRules(_ context.Context, _, _ string) ([]domain.AlertRule, error) {
	return s.alerts, nil
}
func (s *roundTripStore) Create(_ context.Context, _ string, cmd application.CreatePortfolioCommand) (string, error) {
	s.gotPortfolios = append(s.gotPortfolios, cmd)
	return "new-p", nil
}
func (s *roundTripStore) CreateWatchlist(_ context.Context, _ string, cmd application.WatchlistCommand) (string, error) {
	s.gotWatchlists = append(s.gotWatchlists, cmd)
	return "new-w", nil
}
func (s *roundTripStore) CreateRule(_ context.Context, _ string, rule domain.AlertRule) (string, error) {
	s.gotAlerts = append(s.gotAlerts, rule)
	return "new-a", nil
}
func (s *roundTripStore) ListByUser(_ context.Context, _ string) ([]domain.Trade, error) {
	return s.trades, nil
}
func (s *roundTripStore) CreateTrade(_ context.Context, _, portfolioID string, cmd application.TradeCommand) (string, error) {
	s.gotTradeBooks = append(s.gotTradeBooks, portfolioID)
	s.gotTrades = append(s.gotTrades, cmd)
	return "new-t", nil
}

// adapters, because the two handlers name the same operation differently.
type wlReader struct{ *roundTripStore }

func (w wlReader) List(ctx context.Context, userID string) ([]domain.Watchlist, error) {
	return w.ListWatchlists(ctx, userID)
}

type wlWriter struct{ *roundTripStore }

func (w wlWriter) Create(ctx context.Context, userID string, cmd application.WatchlistCommand) (string, error) {
	return w.CreateWatchlist(ctx, userID, cmd)
}

type tradeWriter struct{ *roundTripStore }

func (t tradeWriter) Create(ctx context.Context, userID, portfolioID string, cmd application.TradeCommand) (string, error) {
	return t.CreateTrade(ctx, userID, portfolioID, cmd)
}

// A backup is only a backup if restoring it gives back what was there. Every
// field added to a holding or an alert rule since has to survive the trip; the
// two handlers pass whole structs, and this is what pins that they keep doing so.
func TestBackupRestoreRoundTripKeepsEveryField(t *testing.T) {
	store := &roundTripStore{
		portfolios: []domain.Portfolio{{
			ID: "p1", Name: "核心组合", Description: "长期持有", CashAmount: 1234.56,
			RiskProfile: domain.RiskProfileAggressive,
			Holdings: []domain.Holding{{
				Code: "110011", Name: "易方达优质精选混合", Amount: 8500,
				CostAmount: 10000, YesterdayGain: -12.5, HoldingGain: -1500,
			}},
		}},
		watchlists: []domain.Watchlist{{
			ID: "w1", Name: "候选池",
			Items: []domain.WatchlistItem{{Code: "600519", Note: "等回调"}},
		}},
		trades: []domain.Trade{{
			ID: "t1", PortfolioID: "p1", Code: "110011", Name: "易方达优质精选混合",
			Side: domain.TradeSideBuy, TradeDate: "2026-01-05", Amount: 10000,
			Shares: tradeShares(9500.5), Fee: 1.5, Note: "首次建仓",
		}},
		alerts: []domain.AlertRule{{
			ID: "a1", PortfolioID: "p1", Name: "止损 -15%",
			Metric: domain.MetricHoldingGainPct, Comparator: domain.ComparatorLT,
			Threshold: -15, Code: "110011", Severity: domain.SeverityCritical,
			Channels: []string{"inapp", "smtp"}, CooldownMinutes: 120,
			QuietFrom: "22:00", QuietTo: "08:00", Enabled: true,
		}},
	}
	r := newTestRouter(RouterArgs{
		BackupHandler:  NewBackupHandler(store, wlReader{store}, store, store),
		RestoreHandler: NewRestoreHandler(store, wlWriter{store}, store, tradeWriter{store}),
		AllowedOrigins: []string{"*"},
	})

	// Export.
	exportRec := httptest.NewRecorder()
	r.ServeHTTP(exportRec, httptest.NewRequest(http.MethodGet, "/api/backup", nil))
	if exportRec.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", exportRec.Code, exportRec.Body.String())
	}
	body := exportRec.Body.Bytes()

	// Restore the very bytes that were exported.
	restoreRec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/backup/restore", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(restoreRec, req)
	if restoreRec.Code != http.StatusOK {
		t.Fatalf("restore status=%d body=%s", restoreRec.Code, restoreRec.Body.String())
	}

	if len(store.gotPortfolios) != 1 || len(store.gotWatchlists) != 1 || len(store.gotAlerts) != 1 || len(store.gotTrades) != 1 {
		t.Fatalf("restored %d portfolios, %d watchlists, %d alerts, %d trades",
			len(store.gotPortfolios), len(store.gotWatchlists), len(store.gotAlerts), len(store.gotTrades))
	}

	original := store.portfolios[0]
	got := store.gotPortfolios[0]
	if got.Name != original.Name || got.Description != original.Description ||
		got.CashAmount != original.CashAmount || got.RiskProfile != original.RiskProfile {
		t.Fatalf("portfolio metadata changed: %+v", got)
	}
	if !reflect.DeepEqual(got.Holdings, original.Holdings) {
		t.Fatalf("holdings changed:\n got  %+v\n want %+v", got.Holdings, original.Holdings)
	}

	if !reflect.DeepEqual(store.gotWatchlists[0].Items, store.watchlists[0].Items) {
		t.Fatalf("watchlist items changed:\n got  %+v\n want %+v",
			store.gotWatchlists[0].Items, store.watchlists[0].Items)
	}

	// The rule comes back with a fresh identity and a re-mapped portfolio, but
	// everything that describes what it does must be unchanged.
	wantRule := store.alerts[0]
	gotRule := store.gotAlerts[0]
	wantRule.ID, wantRule.PortfolioID = "", "new-p"
	if !reflect.DeepEqual(gotRule, wantRule) {
		t.Fatalf("alert rule changed:\n got  %+v\n want %+v", gotRule, wantRule)
	}

	// The ledger is the one thing here the user typed and nothing can rebuild, so
	// every field has to survive, and the row has to land on the re-created
	// portfolio rather than the id from the file.
	wantTrade := store.trades[0]
	gotTrade := store.gotTrades[0]
	if gotTrade.Code != wantTrade.Code || gotTrade.Name != wantTrade.Name ||
		gotTrade.Side != wantTrade.Side || gotTrade.TradeDate != wantTrade.TradeDate ||
		gotTrade.Amount != wantTrade.Amount || gotTrade.Fee != wantTrade.Fee || gotTrade.Note != wantTrade.Note {
		t.Fatalf("trade changed:\n got  %+v\n want %+v", gotTrade, wantTrade)
	}
	if gotTrade.Shares == nil || *gotTrade.Shares != *wantTrade.Shares {
		t.Fatalf("trade shares changed: got %v want %v", gotTrade.Shares, wantTrade.Shares)
	}
	if store.gotTradeBooks[0] != "new-p" {
		t.Fatalf("expected the trade on the re-created portfolio, got %q", store.gotTradeBooks[0])
	}
}

func tradeShares(v float64) *float64 { return &v }

// A trade whose portfolio is not in the file has nowhere to go. Dropping it
// silently would make a partial backup look like a complete restore.
func TestRestoreSkipsTradesWhoseportfolioIsMissing(t *testing.T) {
	store := &roundTripStore{}
	r := newTestRouter(RouterArgs{
		RestoreHandler: NewRestoreHandler(store, wlWriter{store}, store, tradeWriter{store}),
		AllowedOrigins: []string{"*"},
	})
	body := `{"version":1,"trades":[{"portfolio_id":"gone","code":"110011","side":"buy","trade_date":"2026-01-05","amount":100}]}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/backup/restore", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(store.gotTrades) != 0 {
		t.Fatalf("expected the orphan trade to be skipped, got %+v", store.gotTrades)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("备份里没有它所属的组合")) {
		t.Fatalf("expected the skip to be reported, got %s", rec.Body.String())
	}
}

// A file exported before trades existed has no "trades" key at all, and must
// still restore. This is why the envelope version stays 1.
func TestRestoreAcceptsABackupWithNoTradesKey(t *testing.T) {
	store := &roundTripStore{}
	r := newTestRouter(RouterArgs{
		RestoreHandler: NewRestoreHandler(store, wlWriter{store}, store, tradeWriter{store}),
		AllowedOrigins: []string{"*"},
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/backup/restore", bytes.NewBufferString(`{"version":1,"portfolios":[]}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// A field added to one of these structs without being handled would slip through
// the check above only if it were also absent from the fixture. Comparing field
// counts makes that a failure rather than a silent gap.
//
// A count going up is not automatically a bug. Four of AlertRule's fields are
// derived at read time and never stored, so they are correctly absent from the
// backup: PortfolioArchived (from the owning book), RecentFiredCount and
// FiredCountUnknown (counted from the event history), and FiredWindowDays (the
// rule's age against the counting window). What the guard buys is that the question
// gets asked.
func TestBackupFixtureCoversEveryPersistedField(t *testing.T) {
	for _, tc := range []struct {
		name  string
		typ   reflect.Type
		known int
	}{
		{"Holding", reflect.TypeOf(domain.Holding{}), 6},
		{"WatchlistItem", reflect.TypeOf(domain.WatchlistItem{}), 2},
		{"AlertRule", reflect.TypeOf(domain.AlertRule{}), 20},
		{"Trade", reflect.TypeOf(domain.Trade{}), 11},
	} {
		if n := tc.typ.NumField(); n != tc.known {
			t.Errorf("%s now has %d fields, not %d — add it to the round-trip fixture and update this count",
				tc.name, n, tc.known)
		}
	}
}
