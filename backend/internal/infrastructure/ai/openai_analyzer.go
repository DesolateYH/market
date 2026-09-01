package ai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	openai "github.com/sashabaranov/go-openai"
)

// openAIRequestCeiling is the absolute wall clock one HTTP call to the provider
// may take. It is a backstop, not a judgement about how long an answer should
// need: go-openai's default config hands the client an &http.Client{}, whose
// zero Timeout means a provider that accepts the connection and then goes quiet
// — a black-holed gateway, a load balancer with nothing behind it — is waited
// on forever.
//
// Forever is expensive here. The async analysis path runs on a
// context.Background() with only a cancel on it, and the task registry has two
// workers, so two such calls take the whole queue down until someone finds the
// stuck tasks and cancels them by hand. The screenshot import is the one caller
// that already bounds itself (a per-slice deadline), and it sits well inside
// this.
//
// Ten minutes is far above any healthy completion — both entrances cap their
// own output at a few thousand tokens — while still being a number. A var so a
// test does not have to sit through it.
var openAIRequestCeiling = 10 * time.Minute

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
	clientConfig.HTTPClient = &http.Client{Timeout: openAIRequestCeiling}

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

// A 30-holding screenshot slice produces more JSON than GenerateText's 1600
// token ceiling allows; a truncated response surfaces as an opaque JSON parse
// error, so the vision path gets its own headroom.
const visionMaxTokens = 4000

func (a OpenAIAnalyzer) GenerateFromImage(ctx context.Context, systemPrompt string, userPrompt string, img application.ImportImage, config domain.AIConfig) (string, error) {
	clientConfig := openai.DefaultConfig(config.APIKey)
	if config.BaseURL != "" {
		clientConfig.BaseURL = config.BaseURL
	}
	modelName := config.ModelName
	if modelName == "" {
		modelName = openai.GPT4o
	}
	clientConfig.HTTPClient = &http.Client{Timeout: openAIRequestCeiling}

	client := openai.NewClientWithConfig(clientConfig)
	request := openai.ChatCompletionRequest{
		Model: modelName,
		Messages: []openai.ChatCompletionMessage{
			{
				Role:    openai.ChatMessageRoleSystem,
				Content: systemPrompt,
			},
			{
				Role: openai.ChatMessageRoleUser,
				MultiContent: []openai.ChatMessagePart{
					{Type: openai.ChatMessagePartTypeText, Text: userPrompt},
					{
						Type: openai.ChatMessagePartTypeImageURL,
						ImageURL: &openai.ChatMessageImageURL{
							URL:    buildImageDataURL(img),
							Detail: openai.ImageURLDetailHigh,
						},
					},
				},
			},
		},
		Temperature: 0.1,
		MaxTokens:   visionMaxTokens,
	}

	var resp openai.ChatCompletionResponse
	err := retryOnRateLimit(ctx, func() error {
		var callErr error
		resp, callErr = client.CreateChatCompletion(ctx, request)
		return callErr
	})
	if err != nil {
		return "", fmt.Errorf("AI vision request failed: %w", err)
	}
	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("AI vision request returned no choices")
	}

	return resp.Choices[0].Message.Content, nil
}

// A screenshot import fans several slices out at once, which is the one thing in
// this app that can trip a provider's per-minute limit. Left alone a 429 fails
// that slice outright, and the user loses a whole band of holdings to a condition
// that clears in a second or two — so a rate-limited call waits and tries again
// rather than turning a busy provider into a hole in the import.
//
// Only 429. Everything else (a bad key, a refusal, a malformed request) is not
// going to change on a second attempt, and retrying it would just spend the
// slice's deadline before reporting the same thing.
const rateLimitRetries = 3

// The first wait, doubling per attempt: 2s + 4s + 8s at most, well inside a
// slice's own 90s deadline. A var so a test does not have to sit through it.
var rateLimitBackoff = 2 * time.Second

func retryOnRateLimit(ctx context.Context, call func() error) error {
	backoff := rateLimitBackoff
	var err error
	for attempt := 0; attempt <= rateLimitRetries; attempt++ {
		if err = call(); err == nil || !isRateLimited(err) {
			return err
		}
		if attempt == rateLimitRetries {
			break
		}
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			// The slice's own deadline: stop waiting and report the timeout,
			// which reads better than the rate limit that caused it.
			return ctx.Err()
		}
		backoff *= 2
	}
	return err
}

func isRateLimited(err error) bool {
	var apiErr *openai.APIError
	if errors.As(err, &apiErr) {
		return apiErr.HTTPStatusCode == http.StatusTooManyRequests
	}
	var reqErr *openai.RequestError
	if errors.As(err, &reqErr) {
		return reqErr.HTTPStatusCode == http.StatusTooManyRequests
	}
	return false
}
