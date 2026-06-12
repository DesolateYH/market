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
