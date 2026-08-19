package application

import (
	"context"
	"log"

	"market-backend/internal/domain"
)

// AlertExportCap is the most events one download will carry.
//
// The number is stated beside the export button, because a cap nobody is told
// about turns "my alert history" into "some of my alert history" with no way to
// tell which. It is high enough that a normal year of a chatty rule set fits:
// with the default hour-long cooldown a rule can fire a handful of times a day,
// so 20,000 rows is years of a dozen rules.
const AlertExportCap = 20000

// AlertEventExport is one fired event with the names the ids stand for.
//
// The event rows store a portfolio id, which is right for storage and useless in a
// file read next quarter. The page joins the name client-side from a list it
// already has; a download has no such luxury, so the join happens here. The rule's
// name comes off the event itself where it was captured at firing time, and is
// only joined for rows that predate that column.
type AlertEventExport struct {
	Event domain.AlertEvent
	// RuleName and PortfolioName are empty when the thing they name is gone.
	// Empty rather than "已删除" — this is data, and the reader is entitled to
	// see a blank instead of a label the export invented.
	RuleName      string
	PortfolioName string
}

// ExportEvents is the event history behind the current filters, named.
//
// Deleted rules and deleted books do not remove their events: the event is a
// true record of something that fired, and dropping it would silently shorten a
// history that is most useful precisely when looking further back than the rules
// that produced it.
func (s *AlertService) ExportEvents(ctx context.Context, userID, portfolioID, severity string) ([]AlertEventExport, error) {
	events, err := s.ListEvents(ctx, userID, portfolioID, severity, AlertExportCap)
	if err != nil {
		return nil, err
	}

	// Only worth a query if some row is missing its captured name. A failed lookup
	// costs the reader a column, not the download.
	ruleNames := map[string]string{}
	if needsRuleLookup(events) {
		if rules, err := s.alerts.ListRules(ctx, userID); err != nil {
			log.Printf("alert export: rule names unavailable for pre-025 rows: %v", err)
		} else {
			for _, r := range rules {
				ruleNames[r.ID] = r.Name
			}
		}
	}

	// Resolved per distinct book rather than per row: a year of one noisy rule is
	// thousands of events across a handful of books.
	bookNames := map[string]string{}
	out := make([]AlertEventExport, 0, len(events))
	for _, ev := range events {
		name, known := bookNames[ev.PortfolioID]
		if !known {
			if p, err := s.portfolios.Get(ctx, userID, ev.PortfolioID); err == nil {
				name = p.Name
			}
			bookNames[ev.PortfolioID] = name
		}
		// The name it fired under wins over the rule's current one: this is a record
		// of a past firing, and a later rename does not change what happened.
		ruleName := ev.RuleName
		if ruleName == "" {
			ruleName = ruleNames[ev.RuleID]
		}
		out = append(out, AlertEventExport{
			Event: ev, RuleName: ruleName, PortfolioName: name,
		})
	}
	return out, nil
}

// needsRuleLookup reports whether any event lacks the name it fired under, which
// only happens for rows written before migration 025.
func needsRuleLookup(events []domain.AlertEvent) bool {
	for _, ev := range events {
		if ev.RuleName == "" {
			return true
		}
	}
	return false
}
