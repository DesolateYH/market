package domain

import "testing"

func TestNormalizeHoldingTrimsName(t *testing.T) {
	h, err := NormalizeHolding(Holding{Code: "aapl", Amount: 100, Name: "  苹果  "})
	if err != nil {
		t.Fatalf("NormalizeHolding: %v", err)
	}
	if h.Name != "苹果" {
		t.Fatalf("expected trimmed name 苹果, got %q", h.Name)
	}
	if h.Code != "AAPL" {
		t.Fatalf("expected normalized code AAPL, got %q", h.Code)
	}
}

func TestNormalizeHoldingAllowsEmptyName(t *testing.T) {
	h, err := NormalizeHolding(Holding{Code: "AAPL", Amount: 100})
	if err != nil {
		t.Fatalf("NormalizeHolding: %v", err)
	}
	if h.Name != "" {
		t.Fatalf("expected empty name, got %q", h.Name)
	}
}
