package services

import (
	"context"
	"encoding/json"
	"fmt"

	openai "github.com/sashabaranov/go-openai"
)

type AIAnalyzer struct {
	Client    *openai.Client
	ModelName string
}

func NewAIAnalyzer(apiKey, baseURL, modelName string) *AIAnalyzer {
	config := openai.DefaultConfig(apiKey)
	if baseURL != "" {
		config.BaseURL = baseURL
	}
	if modelName == "" {
		modelName = openai.GPT4o
	}

	return &AIAnalyzer{
		Client:    openai.NewClientWithConfig(config),
		ModelName: modelName,
	}
}

func (a *AIAnalyzer) AnalyzePortfolio(portfolioData []map[string]interface{}, totalAmount float64) string {
	portfolioJSON, err := json.MarshalIndent(portfolioData, "", "  ")
	if err != nil {
		return fmt.Sprintf("**数据序列化失败**: %v", err)
	}

	systemPrompt := `你是一个专业的AI基金和证券投资顾问。
你的任务是根据用户提供的持仓数据（包含实时获取的基本面/净值数据），给出深度的分析报告。
请包括以下几个部分：
1. **当前持仓健康度分析**：评价配置比例、行业/类型集中度、当前盈亏或净值状态。
2. **市场趋势预判**：根据当前宏观环境和持仓资产特点，简要分析未来可能的发展趋势。
3. **调仓建议**：具体指出哪些资产建议加仓、减仓或持有，并给出逻辑支撑。
要求：使用 Markdown 格式，语言专业、客观，结构清晰。`

	userPrompt := fmt.Sprintf(`以下是我的当前持仓情况和从数据源抓取的最新数据（总计投入/市值约为 %.2f 元）：
%s

请帮我进行深入分析并给出调仓建议。`, totalAmount, string(portfolioJSON))

	resp, err := a.Client.CreateChatCompletion(
		context.Background(),
		openai.ChatCompletionRequest{
			Model: a.ModelName,
			Messages: []openai.ChatCompletionMessage{
				{
					Role:    openai.ChatMessageRoleSystem,
					Content: systemPrompt,
				},
				{
					Role:    openai.ChatMessageRoleUser,
					Content: userPrompt,
				},
			},
			Temperature: 0.7,
			MaxTokens:   2000,
		},
	)

	if err != nil {
		return fmt.Sprintf("**AI 分析请求失败**: %v\n\n请检查 API Key 和 Base URL 是否配置正确。", err)
	}

	if len(resp.Choices) > 0 {
		return resp.Choices[0].Message.Content
	}
	return "未能获取分析结果。"
}
