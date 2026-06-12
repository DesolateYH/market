package ai

import (
	"context"
	"fmt"

	"market-backend/internal/domain"

	openai "github.com/sashabaranov/go-openai"
)

type OpenAIAnalyzer struct{}

func NewOpenAIAnalyzer() OpenAIAnalyzer {
	return OpenAIAnalyzer{}
}

func (a OpenAIAnalyzer) AnalyzePortfolio(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig) (string, error) {
	systemPrompt, userPrompt, err := BuildPortfolioAnalysisMessages(analysis)
	if err != nil {
		return "", err
	}
	return a.GenerateText(ctx, systemPrompt, userPrompt, config)
}

func (a OpenAIAnalyzer) GenerateText(ctx context.Context, systemPrompt string, userPrompt string, config domain.AIConfig) (string, error) {
	clientConfig := openai.DefaultConfig(config.APIKey)
	if config.BaseURL != "" {
		clientConfig.BaseURL = config.BaseURL
	}
	modelName := config.ModelName
	if modelName == "" {
		modelName = openai.GPT4o
	}

	client := openai.NewClientWithConfig(clientConfig)
	resp, err := client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: modelName,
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
		Temperature: 0.1,
		MaxTokens:   1600,
	})
	if err != nil {
		return "", fmt.Errorf("AI text request failed: %w", err)
	}
	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("AI text request returned no choices")
	}

	return resp.Choices[0].Message.Content, nil
}
