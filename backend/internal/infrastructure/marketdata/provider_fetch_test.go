package marketdata

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

// stubEndpoints points every upstream at one test server.
func stubProvider(t *testing.T, h http.HandlerFunc) Provider {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	p := NewProvider(ProviderArgs{})
	p.endpoints = endpoints{yahoo: srv.URL, eastMoney: srv.URL, tuShare: srv.URL, fundDetail: srv.URL}
	return p
}

func TestFetchYahooReturnsAQuote(t *testing.T) {
	p := stubProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "AAPL") {
			t.Errorf("code missing from the request path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"chart":{"result":[{"meta":{"symbol":"AAPL","shortName":"Apple Inc.","regularMarketPrice":190.5,"previousClose":188,"currency":"USD","instrumentType":"EQUITY"}}]}}`))
	})

	q, err := p.Quote(context.Background(), "AAPL", "")
	if err != nil {
		t.Fatalf("Quote: %v", err)
	}
	if q.Name != "Apple Inc." || q.Price != 190.5 || q.Close != 188 {
		t.Fatalf("quote = %+v", q)
	}
}

func TestFetchYahooTurns404IntoAnUnrecognizedCode(t *testing.T) {
	p := stubProvider(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	_, err := p.Quote(context.Background(), "NOPE", "")
	if !errors.Is(err, domain.ErrUnrecognizedCode) {
		t.Fatalf("err = %v, want ErrUnrecognizedCode", err)
	}
}

func TestFetchYahooReportsAServerError(t *testing.T) {
	p := stubProvider(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	})

	_, err := p.Quote(context.Background(), "AAPL", "")
	if err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("err = %v, want it to name the status", err)
	}
}

func TestFetchEastMoneyReturnsAFundQuote(t *testing.T) {
	p := stubProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "pingzhongdata") {
			w.WriteHeader(http.StatusNotFound) // detail enrichment is best-effort
			return
		}
		_, _ = w.Write([]byte(`{"Success":true,"Datas":[{"FCODE":"110011","SHORTNAME":"易方达优质精选","NAV":"3.5","NAVCHGRT":"1.2","PDATE":"2026-07-27"}]}`))
	})

	q, err := p.Quote(context.Background(), "110011", "")
	if err != nil {
		t.Fatalf("Quote: %v", err)
	}
	if q.Code != "110011" || q.Name != "易方达优质精选" || q.PctChg != 1.2 {
		t.Fatalf("quote = %+v", q)
	}
}

func TestFetchEastMoneyReportsAServerError(t *testing.T) {
	p := stubProvider(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	_, err := p.Quote(context.Background(), "110011", "")
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("err = %v, want it to name the status", err)
	}
}

func TestFetchTuShareIsUsedWhenATokenIsPresent(t *testing.T) {
	var gotBody string
	p := stubProvider(t, func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(buf)
		gotBody = string(buf)
		_, _ = w.Write([]byte(`{"code":0,"data":{"items":[["600519.SH","20260727",1688.8,0.75]]}}`))
	})

	q, err := p.Quote(context.Background(), "600519.SS", "tok-123")
	if err != nil {
		t.Fatalf("Quote: %v", err)
	}
	if q.Source != "TuShare" || q.Close != 1688.8 || q.PctChg != 0.75 {
		t.Fatalf("quote = %+v", q)
	}
	if !strings.Contains(gotBody, "tok-123") || !strings.Contains(gotBody, "600519.SH") {
		t.Fatalf("request body = %s", gotBody)
	}
}

func TestFetchTuShareReportsAServerError(t *testing.T) {
	p := stubProvider(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})

	_, err := p.Quote(context.Background(), "600519.SS", "tok")
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("err = %v, want it to name the status", err)
	}
}

func TestQuoteWithoutATokenFallsBackToYahooForAShares(t *testing.T) {
	var hit string
	p := stubProvider(t, func(w http.ResponseWriter, r *http.Request) {
		hit = r.URL.Path
		_, _ = w.Write([]byte(`{"chart":{"result":[{"meta":{"symbol":"600519.SS","regularMarketPrice":1,"previousClose":1}}]}}`))
	})

	if _, err := p.Quote(context.Background(), "600519.SS", "  "); err != nil {
		t.Fatalf("Quote: %v", err)
	}
	if !strings.Contains(hit, "chart") {
		t.Fatalf("expected the Yahoo chart endpoint, got %q", hit)
	}
}
