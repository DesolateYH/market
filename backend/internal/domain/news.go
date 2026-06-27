package domain

import (
	"crypto/sha1"
	"encoding/hex"
	"strings"
	"time"
)

// News categories. Each feed is tagged with exactly one of these so the
// frontend can offer a "by category" filter without any text classification.
const (
	NewsCategoryHeadline = "要闻"
	NewsCategoryStock    = "股市"
	NewsCategoryMacro    = "宏观"
	NewsCategoryGlobal   = "全球"
)

// NewsCategories returns the distinct categories present in the feed registry,
// in display order. Used to populate the category filter.
func NewsCategories() []string {
	return distinctInOrder(func(f NewsFeed) string { return f.Category })
}

// NewsItem is one piece of financial news with a click-through URL to the
// source article. It is global/public — there is no per-user scoping.
type NewsItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Summary     string `json:"summary,omitempty"`
	URL         string `json:"url"`
	SourceKey   string `json:"source_key"`
	SourceLabel string `json:"source_label"`
	Category    string `json:"category"`
	PublishedAt int64  `json:"published_at"`
	FetchedAt   int64  `json:"fetched_at"`
}

// NewsParserKind selects which parser the fetcher uses for a feed's response.
type NewsParserKind string

const (
	ParserEastMoney    NewsParserKind = "eastmoney"
	ParserSina         NewsParserKind = "sina"
	ParserWallstreetcn NewsParserKind = "wallstreetcn"
)

// NewsFeed describes one upstream endpoint plus the source/category labels its
// items inherit. Adding or removing a feed = editing the Feeds() list.
type NewsFeed struct {
	SourceKey   string
	SourceLabel string
	Category    string
	Endpoint    string
	Parser      NewsParserKind
}

// Feeds is the curated v1 registry of financial-news endpoints. Endpoints were
// verified against the live public JSON APIs; each carries its own source +
// category tag. The CN hosts (eastmoney/sina) must bypass any outbound proxy
// (see deploy NO_PROXY), same as the market-data hosts.
func Feeds() []NewsFeed {
	const (
		eastmoneyCol = "https://np-listapi.eastmoney.com/comm/web/getNewsByColumns?client=web&biz=web_news&order=1&needInteractData=0&page_index=1&page_size=30&req_trace=market&fields=code,title,summary,showTime&types=1,20&column="
		sinaRoll     = "https://feed.mix.sina.com.cn/api/roll/get?pageid=153&num=30&page=1&lid="
		wscnFlow     = "https://api-one-wscn.awtmt.com/apiv1/content/information-flow?accept=article&limit=30&channel="
	)
	return []NewsFeed{
		{SourceKey: "eastmoney", SourceLabel: "东方财富", Category: NewsCategoryHeadline, Parser: ParserEastMoney, Endpoint: eastmoneyCol + "350"},
		{SourceKey: "eastmoney", SourceLabel: "东方财富", Category: NewsCategoryStock, Parser: ParserEastMoney, Endpoint: eastmoneyCol + "354"},
		{SourceKey: "eastmoney", SourceLabel: "东方财富", Category: NewsCategoryMacro, Parser: ParserEastMoney, Endpoint: eastmoneyCol + "352"},
		{SourceKey: "eastmoney", SourceLabel: "东方财富", Category: NewsCategoryGlobal, Parser: ParserEastMoney, Endpoint: eastmoneyCol + "356"},
		{SourceKey: "sina", SourceLabel: "新浪财经", Category: NewsCategoryHeadline, Parser: ParserSina, Endpoint: sinaRoll + "2516"},
		{SourceKey: "sina", SourceLabel: "新浪财经", Category: NewsCategoryMacro, Parser: ParserSina, Endpoint: sinaRoll + "2515"},
		{SourceKey: "sina", SourceLabel: "新浪财经", Category: NewsCategoryGlobal, Parser: ParserSina, Endpoint: sinaRoll + "2517"},
		{SourceKey: "wallstreetcn", SourceLabel: "华尔街见闻", Category: NewsCategoryGlobal, Parser: ParserWallstreetcn, Endpoint: wscnFlow + "global-channel"},
	}
}

// NewsSource is a distinct upstream source for the "by source" filter.
type NewsSource struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// NewsSources returns the distinct sources in the feed registry (de-duped,
// preserving first-seen order), for the source filter.
func NewsSources() []NewsSource {
	seen := map[string]bool{}
	out := []NewsSource{}
	for _, f := range Feeds() {
		if seen[f.SourceKey] {
			continue
		}
		seen[f.SourceKey] = true
		out = append(out, NewsSource{Key: f.SourceKey, Label: f.SourceLabel})
	}
	return out
}

// NewsItemID derives a stable de-dup key from the article URL, so the same
// article fetched twice (or surfaced by two feeds) collapses to one row.
func NewsItemID(url string) string {
	sum := sha1.Sum([]byte(strings.TrimSpace(url)))
	return hex.EncodeToString(sum[:])
}

// CNTime is the location used to interpret upstream timestamps that lack a zone
// (e.g. EastMoney's "2026-06-28 00:15:00"). Falls back to a fixed +08:00 offset
// when the tz database is unavailable (minimal container images).
var CNTime = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("CST", 8*3600)
}()

func distinctInOrder(pick func(NewsFeed) string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, f := range Feeds() {
		v := pick(f)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}
