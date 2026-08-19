package httpapi

import (
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

func exportedEvents() []application.AlertEventExport {
	return []application.AlertEventExport{
		{
			Event: domain.AlertEvent{
				ID: "e1", RuleID: "r1", PortfolioID: "p1",
				// 2026-03-02 15:30 Shanghai, written here in UTC.
				FiredAt:  time.Date(2026, 3, 2, 7, 30, 0, 0, time.UTC),
				Severity: domain.SeverityWarning, Message: "回撤超过 10%",
				ObservedValue: -12.53, Threshold: -10,
			},
			RuleName: "回撤看门狗", PortfolioName: "主组合",
		},
		{
			// The rule and the book are both gone; the event still happened.
			Event: domain.AlertEvent{
				ID: "e2", RuleID: "gone", PortfolioID: "gone",
				FiredAt:  time.Date(2026, 2, 1, 2, 0, 0, 0, time.UTC),
				Severity: domain.SeverityInfo, Message: "现金占比低于 5%",
				ObservedValue: 4.2, Threshold: 5,
			},
		},
	}
}

func TestAlertEventExportCarriesTheNamesAndTheNumbers(t *testing.T) {
	auc := &fakeAlertUC{exportRows: exportedEvents()}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/alert-events/export", nil)
	newAlertRouter(t, auc).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("content-type=%q", ct)
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, bom) {
		t.Fatal("no UTF-8 BOM: Excel reads the Chinese columns as mojibake without it")
	}
	if !strings.Contains(rec.Header().Get("Content-Disposition"), "alert-events.csv") {
		t.Fatalf("disposition=%q", rec.Header().Get("Content-Disposition"))
	}

	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, bom))).ReadAll()
	if err != nil {
		t.Fatalf("unparseable csv: %v\n%s", err, body)
	}
	if len(rows) != 3 {
		t.Fatalf("rows=%d, want header + 2 events", len(rows))
	}
	header := strings.Join(rows[0], ",")
	if header != "fired_at,portfolio,rule,severity,message,observed_value,threshold" {
		t.Fatalf("header=%q", header)
	}
	// The names, not the ids: a file of UUIDs is the thing this export exists to
	// avoid, and neither id appears anywhere in it.
	if rows[1][1] != "主组合" || rows[1][2] != "回撤看门狗" {
		t.Fatalf("names missing from the row: %q", rows[1])
	}
	if strings.Contains(body, "r1") || strings.Contains(body, "p1") {
		t.Fatalf("an opaque id leaked into the file:\n%s", body)
	}
	// Market time, so the timestamps line up with the page rather than shifting
	// back a day in a western zone.
	if rows[1][0] != "2026-03-02 15:30:00" {
		t.Fatalf("fired_at=%q, want Shanghai wall-clock", rows[1][0])
	}
	if rows[1][5] != "-12.53" || rows[1][6] != "-10" {
		t.Fatalf("numbers were reshaped: observed=%q threshold=%q", rows[1][5], rows[1][6])
	}
}

// An event that outlived its rule is exactly what an export of old history is
// for. It must be a row with an empty name, not a dropped row and not "已删除".
func TestAlertEventExportLeavesAMissingNameBlank(t *testing.T) {
	auc := &fakeAlertUC{exportRows: exportedEvents()}
	rec := httptest.NewRecorder()
	newAlertRouter(t, auc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/alert-events/export", nil))

	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(rec.Body.String(), bom))).ReadAll()
	if err != nil {
		t.Fatalf("unparseable csv: %v", err)
	}
	if rows[2][1] != "" || rows[2][2] != "" {
		t.Fatalf("a missing name was filled in: %q", rows[2])
	}
	if rows[2][4] != "现金占比低于 5%" {
		t.Fatalf("the event's own message must survive: %q", rows[2])
	}
}

// The download is reached from a filtered page, so it has to be the same slice
// the user was looking at — not the whole history under a filtered heading.
func TestAlertEventExportHonoursThePageFilters(t *testing.T) {
	auc := &fakeAlertUC{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/alert-events/export?portfolio_id=p9&severity=warning", nil)
	newAlertRouter(t, auc).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if auc.exportBook != "p9" || auc.exportSeverity != "warning" {
		t.Fatalf("filters dropped: book=%q severity=%q", auc.exportBook, auc.exportSeverity)
	}
}

// The same validation as the JSON list: a typo in the severity is a 400 rather
// than a file that quietly contains everything.
func TestAlertEventExportRejectsAnUnknownSeverity(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/alert-events/export?severity=urgent", nil)
	newAlertRouter(t, &fakeAlertUC{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400", rec.Code)
	}
}

// A message beginning with = is a formula to Excel, and these messages are
// partly user-authored rule text.
func TestAlertEventExportNeutralisesAFormulaCell(t *testing.T) {
	auc := &fakeAlertUC{exportRows: []application.AlertEventExport{{
		Event:    domain.AlertEvent{ID: "e1", Severity: domain.SeverityInfo, Message: "=1+1"},
		RuleName: "=cmd|' /c calc'!A1",
	}}}
	rec := httptest.NewRecorder()
	newAlertRouter(t, auc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/alert-events/export", nil))

	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(rec.Body.String(), bom))).ReadAll()
	if err != nil {
		t.Fatalf("unparseable csv: %v", err)
	}
	if !strings.HasPrefix(rows[1][2], "'") || !strings.HasPrefix(rows[1][4], "'") {
		t.Fatalf("a formula cell was left live: %q", rows[1])
	}
}

// The rule filter has to reach both the list and the download, or the file quietly
// contains a wider slice than the page it was started from.
func TestAlertEventsCarryTheRuleFilter(t *testing.T) {
	auc := &fakeAlertUC{}
	rec := httptest.NewRecorder()
	newAlertRouter(t, auc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/alert-events?rule_id=r7", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if auc.eventsRule != "r7" {
		t.Fatalf("list rule filter = %q", auc.eventsRule)
	}

	rec = httptest.NewRecorder()
	newAlertRouter(t, auc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/alert-events/export?rule_id=r7", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("export status=%d", rec.Code)
	}
	if auc.exportRule != "r7" {
		t.Fatalf("export rule filter = %q", auc.exportRule)
	}
}
