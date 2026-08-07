package domain

import "testing"

func TestJobKindValid(t *testing.T) {
	if !JobKindRunPortfolioAnalysis.Valid() {
		t.Fatal("run_portfolio_analysis should be valid")
	}
	if !JobKindEvaluateAlerts.Valid() {
		t.Fatal("evaluate_alerts should be valid")
	}
	if !JobKindGenerateReport.Valid() {
		t.Fatal("generate_report should be valid")
	}
	if !JobKindGenerateRecommendation.Valid() {
		t.Fatal("generate_recommendation should be valid")
	}
	if JobKind("bogus").Valid() {
		t.Fatal("bogus kind should be invalid")
	}
}

func TestJobRunStatusValid(t *testing.T) {
	for _, s := range []JobRunStatus{JobRunStatusRunning, JobRunStatusCompleted, JobRunStatusFailed} {
		if !s.Valid() {
			t.Fatalf("expected %q valid", s)
		}
	}
	if JobRunStatus("nope").Valid() {
		t.Fatal("nope should be invalid")
	}
}

func TestValidateScheduledJob(t *testing.T) {
	if err := ValidateScheduledJob("", JobKindRunPortfolioAnalysis); err == nil {
		t.Fatal("expected error for blank name")
	}
	if err := ValidateScheduledJob("daily", JobKind("bogus")); err == nil {
		t.Fatal("expected error for bad kind")
	}
	if err := ValidateScheduledJob("daily", JobKindRunPortfolioAnalysis); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
}

// The scheduler dispatches by kind, and an unknown kind fails the run with "no
// handler". A kind added to the constant block but not to Valid() is rejected at
// creation instead, which reads as a UI bug rather than a missing case.
func TestRefreshBacktestIsAValidJobKind(t *testing.T) {
	if !JobKindRefreshBacktest.Valid() {
		t.Fatal("refresh_backtest must be creatable")
	}
	if err := ValidateScheduledJob("每日回测刷新", JobKindRefreshBacktest); err != nil {
		t.Fatalf("ValidateScheduledJob: %v", err)
	}
}
