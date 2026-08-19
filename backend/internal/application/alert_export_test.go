package application

import (
	"context"
	"testing"
	"time"

	"market-backend/internal/domain"
)

// exportAlerts is an AlertRepo whose event list is a fixed page, so the tests
// below are about the naming and the cap rather than about SQL.
type exportAlerts struct {
	AlertRepo
	rules      []domain.AlertRule
	events     []domain.AlertEvent
	rulesErr   error
	askedLimit int
	askedBook  string
	askedSev   string
}

func (f *exportAlerts) ListRules(context.Context, string) ([]domain.AlertRule, error) {
	return f.rules, f.rulesErr
}

func (f *exportAlerts) ListEvents(_ context.Context, _, severity string, limit int) ([]domain.AlertEvent, error) {
	f.askedLimit, f.askedSev = limit, severity
	return f.events, nil
}

func (f *exportAlerts) ListEventsByPortfolio(_ context.Context, _, portfolioID string, limit int) ([]domain.AlertEvent, error) {
	f.askedLimit, f.askedBook = limit, portfolioID
	return f.events, nil
}

func exportEvent(id, ruleID, bookID string) domain.AlertEvent {
	return domain.AlertEvent{
		ID: id, RuleID: ruleID, PortfolioID: bookID,
		FiredAt: time.Unix(1700000000, 0), Severity: domain.SeverityWarning,
		Message: "回撤超过 10%", ObservedValue: -12.5, Threshold: -10,
	}
}

func exportService(t *testing.T, repo *exportAlerts, books *fakePortfolioRepo) *AlertService {
	t.Helper()
	return NewAlertService(AlertServiceArgs{Alerts: repo, Portfolios: books})
}

// A file of UUIDs is not an export. The whole reason to leave the page is to
// have something readable next month, and the event rows carry ids only.
func TestExportEventsNamesTheRuleAndTheBook(t *testing.T) {
	repo := &exportAlerts{
		rules:  []domain.AlertRule{{ID: "r1", Name: "回撤看门狗", PortfolioID: "p1"}},
		events: []domain.AlertEvent{exportEvent("e1", "r1", "p1")},
	}
	books := newFakePortfolioRepo()
	books.put("p1", domain.Portfolio{ID: "p1", Name: "主组合"})

	rows, err := exportService(t, repo, books).ExportEvents(context.Background(), "u1", AlertEventFilter{})
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if rows[0].RuleName != "回撤看门狗" || rows[0].PortfolioName != "主组合" {
		t.Fatalf("names not resolved: %+v", rows[0])
	}
	if rows[0].Event.ID != "e1" {
		t.Fatalf("the event itself must come through untouched: %+v", rows[0].Event)
	}
}

// A rule deleted after it fired is the common case for old history — and the
// event is still a true record of something that happened. Dropping the row
// would quietly shorten the history; blanking the name would claim the rule
// never had one.
func TestExportEventsKeepsAnEventWhoseRuleIsGone(t *testing.T) {
	repo := &exportAlerts{events: []domain.AlertEvent{exportEvent("e1", "deleted", "p1")}}
	books := newFakePortfolioRepo()

	rows, err := exportService(t, repo, books).ExportEvents(context.Background(), "u1", AlertEventFilter{})
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("an event outliving its rule was dropped: %+v", rows)
	}
	if rows[0].RuleName != "" || rows[0].PortfolioName != "" {
		t.Fatalf("a missing name must stay empty rather than be invented: %+v", rows[0])
	}
}

// The export exists to answer "what fired in this book" and "show me only the
// warnings", so it has to honour the filters the page was showing.
func TestExportEventsPassesTheFiltersThrough(t *testing.T) {
	repo := &exportAlerts{}
	if _, err := exportService(t, repo, newFakePortfolioRepo()).
		ExportEvents(context.Background(), "u1", AlertEventFilter{PortfolioID: "p9", Severity: "warning"}); err != nil {
		t.Fatalf("export: %v", err)
	}
	if repo.askedBook != "p9" {
		t.Fatalf("portfolio filter = %q, want p9", repo.askedBook)
	}
}

// A cap is fine; a silent one is not. The number is asserted here because the UI
// states it beside the button, and the two must be the same number.
func TestExportEventsAsksForTheDisclosedCap(t *testing.T) {
	repo := &exportAlerts{}
	if _, err := exportService(t, repo, newFakePortfolioRepo()).
		ExportEvents(context.Background(), "u1", AlertEventFilter{}); err != nil {
		t.Fatalf("export: %v", err)
	}
	if repo.askedLimit != AlertExportCap {
		t.Fatalf("limit = %d, want the disclosed cap %d", repo.askedLimit, AlertExportCap)
	}
	if AlertExportCap < 1000 {
		t.Fatalf("cap %d is small enough to cut a real history in half", AlertExportCap)
	}
}

// One lookup per distinct book, not one per row: a year of a chatty rule is
// thousands of events over a handful of books.
func TestExportEventsLooksEachBookUpOnce(t *testing.T) {
	repo := &exportAlerts{
		rules: []domain.AlertRule{{ID: "r1", Name: "看门狗", PortfolioID: "p1"}},
		events: []domain.AlertEvent{
			exportEvent("e1", "r1", "p1"), exportEvent("e2", "r1", "p1"), exportEvent("e3", "r1", "p1"),
		},
	}
	books := newFakePortfolioRepo()
	books.put("p1", domain.Portfolio{ID: "p1", Name: "主组合"})

	rows, err := exportService(t, repo, books).ExportEvents(context.Background(), "u1", AlertEventFilter{})
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(rows))
	}
	if books.gets != 1 {
		t.Fatalf("portfolio Get called %d times for 3 events in 1 book", books.gets)
	}
}

// The names are a courtesy; the events are the export. An unreadable rule list
// must not turn a working download into a 500.
func TestExportEventsSurvivesAnUnreadableRuleList(t *testing.T) {
	repo := &exportAlerts{
		rulesErr: context.DeadlineExceeded,
		events:   []domain.AlertEvent{exportEvent("e1", "r1", "p1")},
	}
	rows, err := exportService(t, repo, newFakePortfolioRepo()).
		ExportEvents(context.Background(), "u1", AlertEventFilter{})
	if err != nil {
		t.Fatalf("a failed name lookup must not fail the export: %v", err)
	}
	if len(rows) != 1 || rows[0].RuleName != "" {
		t.Fatalf("rows = %+v", rows)
	}
}

// The name it fired under wins over the rule's current one: an export is a record
// of past firings, and renaming a rule does not change what happened.
func TestExportEventsPrefersTheNameTheEventFiredUnder(t *testing.T) {
	ev := exportEvent("e1", "r1", "p1")
	ev.RuleName = "旧名字"
	repo := &exportAlerts{
		rules:  []domain.AlertRule{{ID: "r1", Name: "新名字", PortfolioID: "p1"}},
		events: []domain.AlertEvent{ev},
	}

	rows, err := exportService(t, repo, newFakePortfolioRepo()).ExportEvents(context.Background(), "u1", AlertEventFilter{})
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if rows[0].RuleName != "旧名字" {
		t.Fatalf("rule name = %q, want the one captured at firing time", rows[0].RuleName)
	}
}

// Rows written before the name was captured still join against the live rule, so
// the existing history does not go blank.
func TestExportEventsFallsBackToTheRuleForOlderRows(t *testing.T) {
	repo := &exportAlerts{
		rules:  []domain.AlertRule{{ID: "r1", Name: "回撤看门狗", PortfolioID: "p1"}},
		events: []domain.AlertEvent{exportEvent("e1", "r1", "p1")}, // no captured name
	}

	rows, err := exportService(t, repo, newFakePortfolioRepo()).ExportEvents(context.Background(), "u1", AlertEventFilter{})
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if rows[0].RuleName != "回撤看门狗" {
		t.Fatalf("rule name = %q, want the join for a pre-025 row", rows[0].RuleName)
	}
}
