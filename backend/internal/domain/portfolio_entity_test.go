package domain

import "testing"

func TestValidatePortfolioName(t *testing.T) {
	if err := ValidatePortfolioName("  "); err == nil {
		t.Fatal("expected error for blank name")
	}
	if err := ValidatePortfolioName("My Portfolio"); err != nil {
		t.Fatalf("expected valid name, got %v", err)
	}
}

func TestParseAnalysisRunStatus(t *testing.T) {
	for _, s := range []AnalysisRunStatus{RunStatusRunning, RunStatusCompleted, RunStatusFailed} {
		if !s.Valid() {
			t.Fatalf("expected %q valid", s)
		}
	}
	if AnalysisRunStatus("bogus").Valid() {
		t.Fatal("expected bogus status invalid")
	}
}

func TestParseTriggeredBy(t *testing.T) {
	if !TriggeredByManual.Valid() {
		t.Fatal("manual should be valid")
	}
	if TriggeredBy("nope").Valid() {
		t.Fatal("nope should be invalid")
	}
}
