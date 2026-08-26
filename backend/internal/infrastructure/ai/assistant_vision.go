package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

// AssistantVision reads a trade confirmation screenshot.
//
// Separate from VisionImportStructurer rather than a mode of it, for the same
// reason the four text extractors are separate: the accuracy comes from a prompt
// that talks about one thing. A holdings list and a settlement note look nothing
// alike, and one prompt describing both reads worse than either.
type AssistantVision struct {
	generator ImageGenerator
}

// Same reason as NewVisionImportStructurer: hard-wiring one provider here meant
// the assistant could only read a trade screenshot on an OpenAI-compatible
// endpoint, and said nothing when it could not.
func NewAssistantVision() AssistantVision {
	return NewAssistantVisionWithGenerator(NewImageAnalyzerDispatcher())
}

func NewAssistantVisionWithGenerator(generator ImageGenerator) AssistantVision {
	return AssistantVision{generator: generator}
}

const assistantVisionSystemPrompt = `你是一个严格的信息抽取器。只输出 JSON 数组，不输出 Markdown、解释或代码块。`

// visionTrade is the wire shape. Shares is a pointer so a row that states no
// share count stays unknown instead of becoming zero shares.
type visionTrade struct {
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Side      string   `json:"side"`
	TradeDate string   `json:"trade_date"`
	Amount    float64  `json:"amount"`
	Shares    *float64 `json:"shares"`
	Fee       float64  `json:"fee"`
}

// TradesFromImage reads every settlement row it can see.
func (v AssistantVision) TradesFromImage(
	ctx context.Context, req application.AssistantImageRequest, config domain.AIConfig,
) ([]domain.TradeProposal, error) {
	if len(req.Image.Bytes) == 0 {
		return []domain.TradeProposal{}, nil
	}
	prompt := fmt.Sprintf(`这是一张证券或基金的成交/交割截图，请逐笔提取交易。
每个元素字段为 code, name, side, trade_date, amount, shares, fee。
code 是标的代码；side 只能是 buy、sell、dividend 三者之一。
trade_date 用 YYYY-MM-DD。今天是 %s，截图上写「今天」「本日」时按这个日期算。
amount 是这笔的成交金额（含费用之外的本金），不是持仓市值也不是盈亏。
shares 是份额或股数；截图上没写就整个省略这个字段，不要填 0。
看不全、被截断的行不要输出。一笔都认不出来时输出 []。
用户随图说的是：%s`, req.Today, req.Note)

	report, err := v.generator.GenerateFromImage(ctx, assistantVisionSystemPrompt, prompt, req.Image, config)
	if err != nil {
		return nil, err
	}
	var rows []visionTrade
	if err := json.Unmarshal([]byte(extractJSONPayload(report)), &rows); err != nil {
		// Half a JSON array must not become half a trade: the whole answer goes.
		return nil, fmt.Errorf("parse assistant vision trades JSON: %w", err)
	}
	trades := make([]domain.TradeProposal, 0, len(rows))
	for _, row := range rows {
		trades = append(trades, domain.TradeProposal{
			Code:      row.Code,
			Name:      row.Name,
			Side:      domain.TradeSide(row.Side),
			TradeDate: row.TradeDate,
			Amount:    row.Amount,
			Shares:    row.Shares,
			Fee:       row.Fee,
		})
	}
	return trades, nil
}
