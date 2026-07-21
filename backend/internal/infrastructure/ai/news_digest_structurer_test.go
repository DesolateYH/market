package ai

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type fakeTextGen struct {
	out      string
	gotUser  string
	gotSys   string
}

func (f *fakeTextGen) GenerateText(_ context.Context, sys, user string, _ domain.AIConfig) (string, error) {
	f.gotSys, f.gotUser = sys, user
	return f.out, nil
}

func TestNewsDigestStructurer_Summarize(t *testing.T) {
	gen := &fakeTextGen{out: `{
		"summary": "市场整体回暖。",
		"industries": [
			{"industry":"半导体","sentiment":"positive","impact":"国产替代加速","articles":["A股芯片大涨"]},
			{"industry":"房地产","sentiment":"negative","impact":"销售下滑","articles":[]}
		],
		"warnings": []
	}`}
	s := NewNewsDigestStructurerWithGenerator(gen)
	items := []domain.NewsItem{{Title: "A股芯片大涨", Summary: "...", SourceLabel: "东方财富"}}

	draft, err := s.Summarize(context.Background(), items, domain.AIConfig{})
	if err != nil {
		t.Fatalf("Summarize: %v", err)
	}
	if draft.Summary == "" || len(draft.Industries) != 2 {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	if draft.Industries[0].Industry != "半导体" || draft.Industries[0].Sentiment != domain.SentimentPositive {
		t.Errorf("industry[0] wrong: %+v", draft.Industries[0])
	}
	// 喂给模型的 user prompt 必须包含文章标题
	if !strings.Contains(gen.gotUser, "A股芯片大涨") {
		t.Errorf("user prompt missing article title: %s", gen.gotUser)
	}
}

func TestNewsDigestStructurer_BadJSON(t *testing.T) {
	gen := &fakeTextGen{out: "这不是JSON"}
	s := NewNewsDigestStructurerWithGenerator(gen)
	_, err := s.Summarize(context.Background(), []domain.NewsItem{{Title: "x"}}, domain.AIConfig{})
	if err == nil {
		t.Fatal("expected error on bad JSON, got nil")
	}
}

func TestNewsDigestStructurer_ToleratesCodeFence(t *testing.T) {
	fenced := "```json\n{\"summary\":\"市场整体回暖。\",\"industries\":[{\"industry\":\"半导体\",\"sentiment\":\"positive\",\"impact\":\"国产替代加速\",\"articles\":[\"A股芯片大涨\"]}],\"warnings\":[]}\n```"
	gen := &fakeTextGen{out: fenced}
	s := NewNewsDigestStructurerWithGenerator(gen)
	draft, err := s.Summarize(context.Background(), []domain.NewsItem{{Title: "A股芯片大涨"}}, domain.AIConfig{})
	if err != nil {
		t.Fatalf("Summarize: %v", err)
	}
	if draft.Summary == "" || len(draft.Industries) != 1 || draft.Industries[0].Industry != "半导体" {
		t.Fatalf("unexpected draft: %+v", draft)
	}
}
