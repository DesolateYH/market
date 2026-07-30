package domain

import "testing"

func TestBenchmarksAreNonEmptyAndNamed(t *testing.T) {
	list := Benchmarks()
	if len(list) == 0 {
		t.Fatal("expected at least one benchmark")
	}
	seen := map[string]bool{}
	for _, b := range list {
		if b.Code == "" || b.Name == "" {
			t.Fatalf("benchmark with empty field: %+v", b)
		}
		if seen[b.Code] {
			t.Fatalf("duplicate benchmark code %q", b.Code)
		}
		seen[b.Code] = true
	}
}

func TestBenchmarksIsACopy(t *testing.T) {
	list := Benchmarks()
	list[0].Name = "tampered"
	if Benchmarks()[0].Name == "tampered" {
		t.Fatal("Benchmarks() handed out the backing array")
	}
}

func TestLookupBenchmark(t *testing.T) {
	b, ok := LookupBenchmark("sh000300")
	if !ok {
		t.Fatal("sh000300 should be a known benchmark")
	}
	if b.Name != "沪深300" {
		t.Fatalf("name = %q, want 沪深300", b.Name)
	}
	if _, ok := LookupBenchmark("  SH000300 "); !ok {
		t.Fatal("lookup should trim and lowercase the code")
	}
	if _, ok := LookupBenchmark("sh999999"); ok {
		t.Fatal("unknown code should not resolve")
	}
	if _, ok := LookupBenchmark(""); ok {
		t.Fatal("empty code should not resolve")
	}
}
