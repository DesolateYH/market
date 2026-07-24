package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"market-backend/internal/domain"

	"github.com/go-resty/resty/v2"
)

type FundSearcher struct {
	client *resty.Client
}

func NewFundSearcher(timeout time.Duration) FundSearcher {
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	return FundSearcher{client: resty.New().SetTimeout(timeout)}
}

func (s FundSearcher) Match(ctx context.Context, name string) ([]domain.FundMatchCandidate, error) {
	query := strings.TrimSpace(name)
	if query == "" {
		return []domain.FundMatchCandidate{}, nil
	}
	endpoint := "https://fundsuggest.eastmoney.com/FundSearch/api/FundSearchAPI.ashx?m=1&key=" + url.QueryEscape(query)
	resp, err := s.client.R().SetContext(ctx).Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("EastMoney fund search failed: %w", err)
	}
	if resp.StatusCode() >= httpStatusBadRequest {
		return nil, fmt.Errorf("EastMoney fund search returned status %d", resp.StatusCode())
	}
	var data eastMoneyFundSearchResponse
	if err := json.Unmarshal(resp.Body(), &data); err != nil {
		return nil, fmt.Errorf("EastMoney fund search parse failed: %w", err)
	}
	out := make([]domain.FundMatchCandidate, 0, len(data.Datas))
	for _, item := range data.Datas {
		confidence := fundMatchConfidence(query, item.Name)
		if confidence <= 0 {
			continue
		}
		out = append(out, domain.FundMatchCandidate{
			Code:       item.Code,
			Name:       item.Name,
			Source:     "EastMoney",
			Confidence: confidence,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Confidence > out[j].Confidence
	})
	if len(out) > 5 {
		out = out[:5]
	}
	return out, nil
}

type eastMoneyFundSearchResponse struct {
	Datas []struct {
		Code string `json:"CODE"`
		Name string `json:"NAME"`
	} `json:"Datas"`
}

func fundMatchConfidence(query string, candidate string) float64 {
	q := normalizeFundName(query)
	c := normalizeFundName(candidate)
	if q == "" || c == "" {
		return 0
	}
	if q == c {
		return 1
	}
	qBase := stripShareClass(q)
	cBase := stripShareClass(c)
	if qBase != "" && qBase == cBase {
		return 0.82
	}
	if strings.Contains(c, q) || strings.Contains(q, c) {
		return 0.7
	}
	common := commonRunePrefix(q, c)
	minLen := min(utf8.RuneCountInString(q), utf8.RuneCountInString(c))
	if minLen == 0 {
		return 0
	}
	score := float64(common) / float64(minLen)
	if score < 0.5 {
		return 0
	}
	return score * 0.65
}

func normalizeFundName(value string) string {
	replacer := strings.NewReplacer(" ", "", "　", "", "-", "", "_", "")
	return strings.ToUpper(replacer.Replace(strings.TrimSpace(value)))
}

var shareClassSuffix = regexp.MustCompile(`(A|B|C|E|I|Y)$`)

func stripShareClass(value string) string {
	return shareClassSuffix.ReplaceAllString(value, "")
}

func commonRunePrefix(a string, b string) int {
	ar := []rune(a)
	br := []rune(b)
	n := min(len(ar), len(br))
	for i := 0; i < n; i++ {
		if ar[i] != br[i] {
			return i
		}
	}
	return n
}

// SearchTheme returns funds whose name matches a theme keyword, without the
// name-similarity filtering Match applies. Used to build an industry pool.
func (s FundSearcher) SearchTheme(ctx context.Context, keyword string) ([]domain.FundMatchCandidate, error) {
	query := strings.TrimSpace(keyword)
	if query == "" {
		return []domain.FundMatchCandidate{}, nil
	}
	endpoint := "https://fundsuggest.eastmoney.com/FundSearch/api/FundSearchAPI.ashx?m=1&key=" + url.QueryEscape(query)
	resp, err := s.client.R().SetContext(ctx).Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("EastMoney theme search failed: %w", err)
	}
	if resp.StatusCode() >= httpStatusBadRequest {
		return nil, fmt.Errorf("EastMoney theme search returned status %d", resp.StatusCode())
	}
	return parseThemeCandidates(resp.Body())
}

func parseThemeCandidates(body []byte) ([]domain.FundMatchCandidate, error) {
	var data eastMoneyFundSearchResponse
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, fmt.Errorf("EastMoney theme search parse failed: %w", err)
	}
	out := make([]domain.FundMatchCandidate, 0, len(data.Datas))
	for _, item := range data.Datas {
		code := strings.TrimSpace(item.Code)
		if code == "" {
			continue
		}
		out = append(out, domain.FundMatchCandidate{Code: code, Name: item.Name, Source: "EastMoney", Confidence: 1})
	}
	return out, nil
}
