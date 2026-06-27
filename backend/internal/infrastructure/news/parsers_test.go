package news

import (
	"testing"

	"market-backend/internal/domain"
)

func TestParseEastMoney(t *testing.T) {
	feed := domain.NewsFeed{SourceKey: "eastmoney", SourceLabel: "东方财富", Category: domain.NewsCategoryHeadline, Parser: domain.ParserEastMoney}
	body := []byte(`{"code":"1","data":{"list":[
		{"code":"202606283785490775","title":"事关黄金！央行、海关总署联合发文","summary":"摘要内容","showTime":"2026-06-28 00:15:00"},
		{"code":"","title":"无代码应忽略","summary":"x","showTime":"2026-06-27 10:00:00"}
	]}}`)
	items, err := parse(feed, body, 9999)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item (empty-code dropped), got %d", len(items))
	}
	it := items[0]
	if it.URL != "https://finance.eastmoney.com/a/202606283785490775.html" {
		t.Fatalf("unexpected url: %s", it.URL)
	}
	if it.Title == "" || it.Summary != "摘要内容" || it.Category != domain.NewsCategoryHeadline {
		t.Fatalf("unexpected item: %+v", it)
	}
	if it.PublishedAt <= 0 {
		t.Fatalf("expected parsed showTime, got %d", it.PublishedAt)
	}
	if it.ID != domain.NewsItemID(it.URL) {
		t.Fatalf("id not derived from url")
	}
}

func TestParseSina(t *testing.T) {
	feed := domain.NewsFeed{SourceKey: "sina", SourceLabel: "新浪财经", Category: domain.NewsCategoryMacro, Parser: domain.ParserSina}
	body := []byte(`{"result":{"data":[
		{"title":"亚马逊会员日线上总消费额超Adobe预期","url":"https://finance.sina.com.cn/x.shtml","ctime":"1782579792","intro":"导读内容"},
		{"title":"","url":"https://finance.sina.com.cn/empty.shtml","ctime":"1782579700","intro":"应忽略"}
	]}}`)
	items, err := parse(feed, body, 9999)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item (empty-title dropped), got %d", len(items))
	}
	it := items[0]
	if it.PublishedAt != 1782579792 || it.Summary != "导读内容" || it.URL != "https://finance.sina.com.cn/x.shtml" {
		t.Fatalf("unexpected item: %+v", it)
	}
}

func TestParseWallstreetcn(t *testing.T) {
	feed := domain.NewsFeed{SourceKey: "wallstreetcn", SourceLabel: "华尔街见闻", Category: domain.NewsCategoryGlobal, Parser: domain.ParserWallstreetcn}
	body := []byte(`{"data":{"items":[
		{"resource_type":"article","resource":{"title":"下半年美元指数何去何从","uri":"https://wallstreetcn.com/articles/3775680","display_time":1782560590,"content_short":"信达证券认为..."}},
		{"resource_type":"live","resource":{"title":"快讯应忽略","uri":"https://wallstreetcn.com/livenews/1","display_time":1782558876,"content_short":""}}
	]}}`)
	items, err := parse(feed, body, 9999)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item (non-article dropped), got %d", len(items))
	}
	it := items[0]
	if it.URL != "https://wallstreetcn.com/articles/3775680" || it.PublishedAt != 1782560590 {
		t.Fatalf("unexpected item: %+v", it)
	}
}

func TestNewItemFallbackPublishedAt(t *testing.T) {
	feed := domain.NewsFeed{SourceKey: "s", SourceLabel: "S", Category: "要闻"}
	it, ok := newItem(feed, "title", "https://x/1", "", 0, 12345)
	if !ok {
		t.Fatal("expected ok")
	}
	if it.PublishedAt != 12345 {
		t.Fatalf("expected fallback to fetchedAt, got %d", it.PublishedAt)
	}
}
