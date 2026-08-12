package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"market-backend/internal/domain"
)

// VerdictStructurer turns one analysis into machine-readable judgements.
//
// It is a second call rather than a second field on the report call, because
// the report is the primary product: asking one response to be both good prose
// and valid JSON makes both worse, and a JSON parse failure would then take the
// report down with it.
type VerdictStructurer struct {
	generator TextGenerator
}

func NewVerdictStructurer() VerdictStructurer {
	return NewVerdictStructurerWithGenerator(NewAnalyzerDispatcher())
}

func NewVerdictStructurerWithGenerator(generator TextGenerator) VerdictStructurer {
	return VerdictStructurer{generator: generator}
}

const verdictSystemPrompt = `你是一位有纪律的组合分析助手，负责把一份已经写好的分析报告压缩成可被未来行情检验的结构化判断。
只输出 JSON 对象，不输出 Markdown、解释或代码块。所有判断只能来自给定的报告与数据，不得引入其中没有的信息。`

// buildVerdictUserPrompt asks for one judgement per holding.
//
// The constraints that matter:
//   - key_assumption is required and must be falsifiable. A confidence number
//     says how sure the model was; this says what it was sure about, which is
//     the only part that helps when reviewing a wrong call months later.
//   - confidence must be spread. A model that answers 80 to everything makes
//     the confidence buckets — the whole reason the field exists — useless.
//   - hold and watch are legitimate answers. Pushing every holding into a
//     direction to look decisive is how a scorecard gets gamed.
func buildVerdictUserPrompt(analysis domain.PortfolioAnalysis) (string, error) {
	payload, err := json.MarshalIndent(analysis, "", "  ")
	if err != nil {
		return "", fmt.Errorf("serialize analysis: %w", err)
	}
	return `请把下面这次分析压缩成每个持仓一条的结构化判断。

输出格式：{"verdicts": [{"code": "", "name": "", "action": "", "confidence": 0, "horizon_days": 0, "key_assumption": "", "rationale": ""}]}

字段要求：
1. code 必须是输入 holdings 里已有的代码，一个代码只出一条，不得新增标的；
2. action 只能是 add（加仓）、trim（减仓）、hold（维持）、watch（观察）、exit（清仓）五者之一；
3. confidence 是 0-100 的整数，表示你对这条判断的把握。**必须按证据强弱拉开差距**：证据充分且相互印证的给 80 以上，只有单一信号或信号互相矛盾的给 60 以下。所有判断都给同一个数值，等于没有给；
4. horizon_days 是这条判断的评估窗口，单位为**交易日**，默认 20；只有当理由明确指向更长周期时才调大；
5. key_assumption 必填，写"这条判断建立在什么之上、什么情况下它会被证伪"，必须是可以被后续数据检验的具体陈述。写"市场向好"这种无法证伪的句子不合格；
6. rationale 一到两句，引用报告里的具体证据（区间收益、排名、资金面、穿透暴露等），不要复述报告的整段文字；
7. **不要为了显得果断而把所有持仓都推向某个方向**：证据不足时 hold 或 watch 就是正确答案，它们不会被计入方向准确率，硬凑方向只会让这份判断更不可信；
8. 判断必须与报告结论一致：报告里说要减的标的不能在这里写 add。

分析数据：
` + string(payload), nil
}

// Verdicts extracts the structured judgements for one analysis.
func (s VerdictStructurer) Verdicts(ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig) ([]domain.VerdictDraft, error) {
	userPrompt, err := buildVerdictUserPrompt(analysis)
	if err != nil {
		return nil, err
	}
	text, err := s.generator.GenerateText(ctx, verdictSystemPrompt, userPrompt, config)
	if err != nil {
		return nil, err
	}
	var set domain.VerdictDraftSet
	if err := json.Unmarshal([]byte(extractJSONPayload(text)), &set); err != nil {
		return nil, fmt.Errorf("parse verdict JSON: %w", err)
	}
	return set.Verdicts, nil
}
