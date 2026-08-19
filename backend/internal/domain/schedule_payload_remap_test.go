package domain

import (
	"encoding/json"
	"testing"
)

// A restored account gets fresh ids for everything, so a schedule carried over from
// a backup points at a portfolio or template that no longer exists. Left alone the
// job runs and fails, or worse targets nothing at all.
func TestRemapPayloadIDsRewritesAPortfolioTarget(t *testing.T) {
	out, err := RemapPayloadIDs(JobKindRunPortfolioAnalysis,
		json.RawMessage(`{"portfolio_id":"old"}`),
		map[string]string{"old": "new"}, nil)
	if err != nil {
		t.Fatalf("RemapPayloadIDs: %v", err)
	}
	var got RunPortfolioAnalysisPayload
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.PortfolioID != "new" {
		t.Fatalf("portfolio_id = %q, want the restored book's id", got.PortfolioID)
	}
}

func TestRemapPayloadIDsRewritesARecommendationTarget(t *testing.T) {
	out, err := RemapPayloadIDs(JobKindGenerateRecommendation,
		json.RawMessage(`{"portfolio_id":"old"}`),
		map[string]string{"old": "new"}, nil)
	if err != nil {
		t.Fatalf("RemapPayloadIDs: %v", err)
	}
	var got GenerateRecommendationPayload
	_ = json.Unmarshal(out, &got)
	if got.PortfolioID != "new" {
		t.Fatalf("portfolio_id = %q", got.PortfolioID)
	}
}

func TestRemapPayloadIDsRewritesAReportTarget(t *testing.T) {
	out, err := RemapPayloadIDs(JobKindGenerateReport,
		json.RawMessage(`{"template_id":"oldT"}`),
		nil, map[string]string{"oldT": "newT"})
	if err != nil {
		t.Fatalf("RemapPayloadIDs: %v", err)
	}
	var got GenerateReportPayload
	_ = json.Unmarshal(out, &got)
	if got.TemplateID != "newT" {
		t.Fatalf("template_id = %q", got.TemplateID)
	}
}

// A target the backup does not contain cannot be remapped, and a job pointed at a
// stale id is worse than one that was never restored: it fails on a schedule, in
// the background, with nobody watching.
func TestRemapPayloadIDsRefusesAnUnknownTarget(t *testing.T) {
	if _, err := RemapPayloadIDs(JobKindRunPortfolioAnalysis,
		json.RawMessage(`{"portfolio_id":"missing"}`),
		map[string]string{"other": "new"}, nil); err == nil {
		t.Fatal("expected a refusal so the caller can report the job as skipped")
	}
}

// A kind that references nothing passes through untouched, including its own
// settings — rewriting it would be a chance to lose them for no reason.
func TestRemapPayloadIDsLeavesATargetlessPayloadAlone(t *testing.T) {
	in := json.RawMessage(`{"horizon_days":90,"runs":200}`)
	out, err := RemapPayloadIDs(JobKindRefreshBacktest, in, nil, nil)
	if err != nil {
		t.Fatalf("RemapPayloadIDs: %v", err)
	}
	var got RefreshBacktestPayload
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.HorizonDays != 90 || got.Runs != 200 {
		t.Fatalf("settings were lost: %+v", got)
	}
}

// An empty payload is what the UI's simplest form sends for a targetless job.
func TestRemapPayloadIDsHandlesAnEmptyPayload(t *testing.T) {
	for _, in := range []json.RawMessage{nil, json.RawMessage(``), json.RawMessage(`{}`)} {
		if _, err := RemapPayloadIDs(JobKindRefreshBacktest, in, nil, nil); err != nil {
			t.Fatalf("empty payload %q: %v", in, err)
		}
	}
}

// A targeting job with no target in its payload at all is broken in the backup
// already; say so rather than restoring a job that cannot run.
func TestRemapPayloadIDsRefusesATargetingJobWithNoTarget(t *testing.T) {
	if _, err := RemapPayloadIDs(JobKindRunPortfolioAnalysis, json.RawMessage(`{}`),
		map[string]string{"old": "new"}, nil); err == nil {
		t.Fatal("expected a refusal for a job with nothing to target")
	}
}

func TestRemapPayloadIDsRejectsUnreadableJSON(t *testing.T) {
	if _, err := RemapPayloadIDs(JobKindRunPortfolioAnalysis, json.RawMessage(`{oops`),
		map[string]string{"old": "new"}, nil); err == nil {
		t.Fatal("expected a decode error rather than a silently empty target")
	}
}
