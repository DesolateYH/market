package ai

import (
	"context"
	"fmt"
	"strings"
	"time"

	"market-backend/internal/domain"

	"github.com/go-resty/resty/v2"
)

type OpenAIWebSearcher struct {
	client *resty.Client
}

func NewOpenAIWebSearcher(timeout time.Duration) OpenAIWebSearcher {
	if timeout == 0 {
		timeout = 20 * time.Second
	}
	client := resty.New()
	client.SetTimeout(timeout)
	return OpenAIWebSearcher{client: client}
}

func (s OpenAIWebSearcher) Search(ctx context.Context, source domain.InformationSource, config domain.AIConfig, portfolioDescriptors []string) domain.SourceResult {
	result := domain.SourceResult{
		ID:        source.ID,
		Name:      source.Name,
		Type:      source.Type,
		FetchedAt: time.Now().UTC(),
	}

	if !strings.HasPrefix(strings.TrimRight(config.BaseURL, "/"), "https://api.openai.com") {
		result.Status = domain.SourceResultStatusSkipped
		result.Error = "OpenAI Web Search 仅支持官方 OpenAI API Base URL"
		return result
	}
	if strings.TrimSpace(config.APIKey) == "" {
		result.Status = domain.SourceResultStatusSkipped
		result.Error = "OpenAI Web Search 缺少 API Key"
		return result
	}

	query := strings.TrimSpace(source.Query)
	holdingsLine := ""
	if len(portfolioDescriptors) > 0 {
		holdingsLine = "\n当前持仓：" + strings.Join(portfolioDescriptors, "、")
	}
	modelName := config.ModelName
	if modelName == "" {
		modelName = "gpt-4o"
	}

	endpoint := strings.TrimRight(config.BaseURL, "/") + "/responses"
	input := fmt.Sprintf(
		"请联网检索并用中文总结对下列投资组合有影响的最新信息（行业动态、公司/基金公告、宏观与政策、市场情绪），"+
			"聚焦近期、可操作的要点，并标注信息日期。检索重点：%s%s",
		query, holdingsLine)
	payload := map[string]any{
		"model": modelName,
		"tools": []map[string]any{
			{"type": "web_search_preview"},
		},
		"input": input,
	}

	var response responsesAPIResponse
	resp, err := s.client.R().
		SetContext(ctx).
		SetHeader("Authorization", "Bearer "+config.APIKey).
		SetHeader("Content-Type", "application/json").
		SetBody(payload).
		SetResult(&response).
		Post(endpoint)
	if err != nil {
		result.Status = domain.SourceResultStatusFailed
		result.Error = err.Error()
		return result
	}
	if resp.StatusCode() >= 400 {
		result.Status = domain.SourceResultStatusFailed
		result.Error = fmt.Sprintf("OpenAI Responses API HTTP %d", resp.StatusCode())
		return result
	}

	result.Status = domain.SourceResultStatusSuccess
	result.Title = source.Name
	result.Summary = response.OutputText
	if result.Summary == "" {
		result.Summary = extractResponsesText(response.Output)
	}
	return result
}

type responsesAPIResponse struct {
	OutputText string                `json:"output_text"`
	Output     []responsesAPIMessage `json:"output"`
}

type responsesAPIMessage struct {
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`
}

func extractResponsesText(output []responsesAPIMessage) string {
	var parts []string
	for _, message := range output {
		for _, content := range message.Content {
			if strings.TrimSpace(content.Text) != "" {
				parts = append(parts, strings.TrimSpace(content.Text))
			}
		}
	}
	return strings.Join(parts, "\n")
}
