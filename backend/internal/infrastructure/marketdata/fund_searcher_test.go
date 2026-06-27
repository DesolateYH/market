package marketdata

import "testing"

func TestFundMatchConfidence(t *testing.T) {
	if got := fundMatchConfidence("鹏华新能源汽车主题混合C", "鹏华新能源汽车主题混合C"); got < 0.99 {
		t.Fatalf("expected exact match confidence near 1, got %f", got)
	}
	if got := fundMatchConfidence("易方达全球成长精选混合(QDII)A", "易方达全球成长精选混合(QDII)C"); got < 0.7 || got >= 0.95 {
		t.Fatalf("expected share-class difference medium confidence, got %f", got)
	}
	if got := fundMatchConfidence("中欧医疗创新股票C", "天弘恒生科技ETF联接(QDII)C"); got >= 0.5 {
		t.Fatalf("expected unrelated low confidence, got %f", got)
	}
}

func TestParseThemeCandidates(t *testing.T) {
	body := []byte(`{"Datas":[{"CODE":"161725","NAME":"招商中证白酒指数C"},{"CODE":"","NAME":"忽略空代码"},{"CODE":"110011","NAME":"易方达优质精选"}]}`)
	out, err := parseThemeCandidates(body)
	if err != nil {
		t.Fatalf("parseThemeCandidates: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(out))
	}
	if out[0].Code != "161725" || out[0].Name != "招商中证白酒指数C" || out[0].Source != "EastMoney" {
		t.Fatalf("unexpected first candidate: %+v", out[0])
	}
}

func TestParseThemeCandidatesBadJSON(t *testing.T) {
	if _, err := parseThemeCandidates([]byte("nope")); err == nil {
		t.Fatal("expected error for bad JSON")
	}
}
