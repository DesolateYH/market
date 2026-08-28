package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"market-backend/internal/domain"
)

// AskAnswerer answers a free-form question about one portfolio.
//
// Context injection rather than tool calling: the ACP provider speaks stdio and
// its tool support is not something this app can rely on, so every path would
// need the fallback anyway. The server assembles the snapshot, the model reads
// it, and one call answers.
type AskAnswerer struct {
	generator TextGenerator
}

func NewAskAnswerer() AskAnswerer {
	return NewAskAnswererWithGenerator(NewAnalyzerDispatcher())
}

func NewAskAnswererWithGenerator(generator TextGenerator) AskAnswerer {
	return AskAnswerer{generator: generator}
}

// askSystemPrompt is where the whole design lives.
//
// A model handed a portfolio snapshot and a question will answer questions the
// snapshot cannot support — a sector breakdown it inferred from fund names, a
// performance figure it estimated. Saying "这个我没有数据" is the behaviour that
// has to be demanded explicitly, because it is the one the model is least
// inclined to produce.
const askSystemPrompt = `你是用户自己的投资组合助理。你只能依据【上下文】里给出的数据回答问题。

硬性规则：
1. **上下文里没有的数据，就回答"这个我没有数据"，并说明缺的是什么**。绝对不要估算、
   不要按常识补全、不要根据基金名称推测它的持仓或行业，也不要引用上下文之外的行情、
   资讯或历史数据；
2. 引用数字时带上它的口径与时间（例如"截至 2026-06-30 的十大重仓，覆盖净值 62%"），
   上下文里标注了限制的数据必须连同限制一起说；
3. 用户问"该买该卖"这类问题时，可以基于上下文给出倾向与理由，但要说明这是依据什么数据、
   以及这些数据的局限；不得承诺收益；
4. 回答用中文，简洁直接，不要复述整个上下文；
5. 结尾不需要免责声明，界面上已经有了。`

// Ask answers one question against the snapshot and the recent turns.
func (a AskAnswerer) Ask(
	ctx context.Context, askCtx domain.AskContext, history []domain.AskTurn, question string, config domain.AIConfig,
) (string, error) {
	return a.AskStream(ctx, askCtx, history, question, config, nil)
}

// AskStream is Ask with the answer handed over as it is written. onDelta may be nil.
func (a AskAnswerer) AskStream(
	ctx context.Context, askCtx domain.AskContext, history []domain.AskTurn, question string,
	config domain.AIConfig, onDelta func(string),
) (string, error) {
	return a.AskStreamWithThought(ctx, askCtx, history, question, config, onDelta, nil)
}

// AskStreamWithThought is AskStream plus onThought, handed each piece of the
// agent's reasoning as it arrives. onThought may be nil.
func (a AskAnswerer) AskStreamWithThought(
	ctx context.Context, askCtx domain.AskContext, history []domain.AskTurn, question string,
	config domain.AIConfig, onDelta func(string), onThought func(string),
) (string, error) {
	payload, err := json.MarshalIndent(askCtx, "", "  ")
	if err != nil {
		return "", fmt.Errorf("serialize ask context: %w", err)
	}

	var prompt strings.Builder
	prompt.WriteString("【上下文】以下是这个组合当前的全部可用数据：\n")
	prompt.Write(payload)
	if len(history) > 0 {
		prompt.WriteString("\n\n【此前的对话】\n")
		for _, turn := range history {
			prompt.WriteString("用户：" + turn.Question + "\n")
			prompt.WriteString("助理：" + turn.Answer + "\n")
		}
	}
	prompt.WriteString("\n\n【当前问题】\n" + question)

	answer, err := generateMaybeStreamingWithThought(ctx, a.generator, askSystemPrompt, prompt.String(), config, onDelta, onThought)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(answer), nil
}
