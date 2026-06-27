package news

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"market-backend/internal/domain"
)

// parse dispatches a feed's raw response body to the matching parser. Each
// parser maps the upstream shape into domain.NewsItem, stamping the feed's
// source/category and the fetch time onto every item.
func parse(feed domain.NewsFeed, body []byte, fetchedAt int64) ([]domain.NewsItem, error) {
	switch feed.Parser {
	case domain.ParserEastMoney:
		return parseEastMoney(feed, body, fetchedAt)
	case domain.ParserSina:
		return parseSina(feed, body, fetchedAt)
	case domain.ParserWallstreetcn:
		return parseWallstreetcn(feed, body, fetchedAt)
	default:
		return nil, fmt.Errorf("unknown parser %q", feed.Parser)
	}
}

// newItem builds a NewsItem with the feed's labels, dropping entries that lack
// a title or URL (nil, false).
func newItem(feed domain.NewsFeed, title, url, summary string, publishedAt, fetchedAt int64) (domain.NewsItem, bool) {
	title = strings.TrimSpace(title)
	url = strings.TrimSpace(url)
	if title == "" || url == "" {
		return domain.NewsItem{}, false
	}
	if publishedAt <= 0 {
		publishedAt = fetchedAt
	}
	return domain.NewsItem{
		ID:          domain.NewsItemID(url),
		Title:       title,
		Summary:     strings.TrimSpace(summary),
		URL:         url,
		SourceKey:   feed.SourceKey,
		SourceLabel: feed.SourceLabel,
		Category:    feed.Category,
		PublishedAt: publishedAt,
		FetchedAt:   fetchedAt,
	}, true
}

// EastMoney: { "data": { "list": [ {code,title,summary,showTime} ] } }
// The article URL is built from the numeric code; showTime is CST without zone.
func parseEastMoney(feed domain.NewsFeed, body []byte, fetchedAt int64) ([]domain.NewsItem, error) {
	var resp struct {
		Data struct {
			List []struct {
				Code     string `json:"code"`
				Title    string `json:"title"`
				Summary  string `json:"summary"`
				ShowTime string `json:"showTime"`
			} `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("eastmoney: %w", err)
	}
	out := make([]domain.NewsItem, 0, len(resp.Data.List))
	for _, n := range resp.Data.List {
		if strings.TrimSpace(n.Code) == "" {
			continue
		}
		url := "https://finance.eastmoney.com/a/" + strings.TrimSpace(n.Code) + ".html"
		var pub int64
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(n.ShowTime), domain.CNTime); err == nil {
			pub = t.Unix()
		}
		if item, ok := newItem(feed, n.Title, url, n.Summary, pub, fetchedAt); ok {
			out = append(out, item)
		}
	}
	return out, nil
}

// Sina: { "result": { "data": [ {title,url,ctime,intro} ] } } — ctime is a
// unix-seconds string.
func parseSina(feed domain.NewsFeed, body []byte, fetchedAt int64) ([]domain.NewsItem, error) {
	var resp struct {
		Result struct {
			Data []struct {
				Title   string `json:"title"`
				URL     string `json:"url"`
				CTime   string `json:"ctime"`
				Intro   string `json:"intro"`
				Summary string `json:"summary"`
			} `json:"data"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("sina: %w", err)
	}
	out := make([]domain.NewsItem, 0, len(resp.Result.Data))
	for _, n := range resp.Result.Data {
		pub, _ := strconv.ParseInt(strings.TrimSpace(n.CTime), 10, 64)
		summary := n.Intro
		if strings.TrimSpace(summary) == "" {
			summary = n.Summary
		}
		if item, ok := newItem(feed, n.Title, n.URL, summary, pub, fetchedAt); ok {
			out = append(out, item)
		}
	}
	return out, nil
}

// Wallstreetcn: { "data": { "items": [ {resource_type, resource:{title,uri,display_time,content_short}} ] } }
// Only article items carry a readable URL we want to surface.
func parseWallstreetcn(feed domain.NewsFeed, body []byte, fetchedAt int64) ([]domain.NewsItem, error) {
	var resp struct {
		Data struct {
			Items []struct {
				ResourceType string `json:"resource_type"`
				Resource     struct {
					Title        string `json:"title"`
					URI          string `json:"uri"`
					DisplayTime  int64  `json:"display_time"`
					ContentShort string `json:"content_short"`
				} `json:"resource"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("wallstreetcn: %w", err)
	}
	out := make([]domain.NewsItem, 0, len(resp.Data.Items))
	for _, it := range resp.Data.Items {
		if it.ResourceType != "article" {
			continue
		}
		r := it.Resource
		if item, ok := newItem(feed, r.Title, r.URI, r.ContentShort, r.DisplayTime, fetchedAt); ok {
			out = append(out, item)
		}
	}
	return out, nil
}
