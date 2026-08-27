package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"market-backend/internal/domain"
)

// DebateAnalyzer runs a portfolio analysis as an argument instead of a summary.
//
// A single call produces a single voice, and a single voice has no incentive to
// state the case against its own conclusion. Splitting it into an advocate, a
// rebuttal that has read the advocate, and a judge that must engage with both
// forces the counter-argument onto the page whether or not it wins.
type DebateAnalyzer struct {
	generator TextGenerator
}

func NewDebateAnalyzer() DebateAnalyzer {
	return NewDebateAnalyzerWithGenerator(NewAnalyzerDispatcher())
}

func NewDebateAnalyzerWithGenerator(generator TextGenerator) DebateAnalyzer {
	return DebateAnalyzer{generator: generator}
}

// DebateRoundError names which round failed, so the caller can say so instead of
// reporting a generic analysis failure.
type DebateRoundError struct {
	Round domain.DebateRound
	Err   error
}

func (e *DebateRoundError) Error() string {
	return fmt.Sprintf("辩论%s失败：%v", e.Round.Label(), e.Err)
}

func (e *DebateRoundError) Unwrap() error { return e.Err }

const debateSharedRules = `所有论据只能来自给定的数据，绝不编造行情数字、持仓、资讯或穿透暴露；
数据里没有的东西就说"数据中没有"。不得给出确定收益承诺。`

const bullSystemPrompt = `你是组合辩论中的看多方。你的任务是尽力找出支持维持或加大当前持仓的证据，
把最强的正面理由讲清楚。这是辩论的一方，不是最终结论，所以你不需要平衡——对手会负责反驳。
` + debateSharedRules

const bearSystemPrompt = `你是组合辩论中的看空方。你已经看到了看多方的完整论证。
你的任务有两件：逐条反驳看多方的论据（指出它依赖的假设、忽略的反证、或数据本身的弱点），
以及指出看多方**完全没有提到**的风险。这是辩论的一方，不是最终结论，所以你不需要平衡。
` + debateSharedRules

const judgeSystemPrompt = `你是组合辩论的裁决方。你看到了同一批数据、看多方的论证与看空方的反驳。
你的任务是写出最终的 Markdown 分析报告。
` + debateSharedRules

// Debate runs the three rounds and returns the transcript plus the judge's
// report.
//
// onRound, when non-nil, is called before each round so the caller can surface
// progress: three sequential model calls is long enough that a silent spinner
// reads as a hang.
func (a DebateAnalyzer) Debate(
	ctx context.Context, analysis domain.PortfolioAnalysis, config domain.AIConfig,
	onRound func(domain.DebateRound),
) (domain.DebateTranscript, string, error) {
	notify := func(round domain.DebateRound) {
		if onRound != nil {
			onRound(round)
		}
	}
	payload, err := json.MarshalIndent(analysis, "", "  ")
	if err != nil {
		return domain.DebateTranscript{}, "", fmt.Errorf("serialize analysis: %w", err)
	}
	evidence := string(payload)

	notify(domain.DebateRoundBull)
	bull, err := a.generator.GenerateText(ctx, bullSystemPrompt, buildBullPrompt(evidence), config)
	if err != nil {
		return domain.DebateTranscript{}, "", &DebateRoundError{Round: domain.DebateRoundBull, Err: err}
	}
	bull = strings.TrimSpace(bull)

	notify(domain.DebateRoundBear)
	bear, err := a.generator.GenerateText(ctx, bearSystemPrompt, buildBearPrompt(evidence, bull), config)
	if err != nil {
		return domain.DebateTranscript{}, "", &DebateRoundError{Round: domain.DebateRoundBear, Err: err}
	}
	bear = strings.TrimSpace(bear)

	notify(domain.DebateRoundJudge)
	report, err := a.generator.GenerateText(ctx, judgeSystemPrompt, buildJudgePrompt(evidence, bull, bear), config)
	if err != nil {
		// The transcript is returned even on a judge failure: the caller falls back
		// to a standard report, and two rounds of argument are still worth keeping.
		return domain.DebateTranscript{Bull: bull, Bear: bear}, "",
			&DebateRoundError{Round: domain.DebateRoundJudge, Err: err}
	}
	return domain.DebateTranscript{Bull: bull, Bear: bear}, strings.TrimSpace(report), nil
}

func buildBullPrompt(evidence string) string {
	return `请为下面这个组合写出**看多方**的论证。

要求：
1. 逐个持仓给出支持维持或加仓的具体证据（区间收益、同类排名、规模、资金面、穿透后的行业暴露等），
   每条都要指明用的是哪个数据；
2. 说明这个组合的结构性优势（分散度、行业配置、成本基准等）在哪里；
3. 如果某个持仓连你也找不到正面证据，直接写"该持仓没有可支持的正面证据"——
   编一条出来会让对手的反驳落空，也让裁决方拿到假的输入；
4. 输出 Markdown，控制在 800 字以内。

数据：
` + evidence
}

func buildBearPrompt(evidence, bull string) string {
	return `请为下面这个组合写出**看空方**的反驳。

要求：
1. 逐条回应看多方的论据：它依赖了什么假设、忽略了什么反证、或者那个数据本身有什么问题；
2. 指出看多方**完全没有提到**的风险（集中度、穿透后的隐性重叠、数据陈旧、追高位置、流动性等）；
3. 如果看多方的某条论据你认为确实成立，直说"这条成立"——为反对而反对会让裁决方无法分辨哪些分歧是真的；
4. 输出 Markdown，控制在 800 字以内。

数据：
` + evidence + `

看多方的论证：
` + bull
}

// buildJudgePrompt requires each conclusion to engage with both sides.
//
// Without that rule the judge tends to restate the bull case and append the bear
// case as a "风险提示" paragraph — which is exactly the single-voice report with
// extra steps.
//
// The report's shape matches the standard one (see portfolioAnalysisSystemPrompt):
// both are rendered by ReportPanel, which shows what sits above the first `##`
// and folds the rest. 分歧点 and 双方共识 stay their own sections — they are the
// whole reason this mode costs three calls, and folding them into a risk
// paragraph is the single-voice report again.
func buildJudgePrompt(evidence, bull, bear string) string {
	return `请综合看多方与看空方的论证，写出最终的 Markdown 分析报告。

报告的形状（硬性）：
1. 开头先写**一句话结论**，**必须在任何 ## 标题之前**：不超过 40 字，是组合层面的判断，带上一个具体数字，不要在这里给买入卖出动作；
2. 紧接着 3-5 条**依据 bullet**，同样必须在任何 ## 标题之前：每条不超过 30 字，**必须带数字与口径**；某条依据双方有分歧时，标出你采信了哪一方；
3. 然后依次是这六个 ## 段落，每段不超过 150 字，用 bullet 而不是成段散文：
## 持仓结构与集中度
## 数据质量与行情缺失
## 分歧点
## 双方共识
## 主要风险
## 观察清单
4. **分歧点**写双方在哪些问题上意见相反，以及你采信哪一方、依据是什么。每个结论都要同时提到双方的相关论点，不能只复述其中一方；
5. **双方共识**把双方都认同的结论单独列出——它们的可信度高于有分歧的部分；
6. 观察清单要可执行，但不要给出确定收益承诺；
7. 结尾不需要免责声明，界面上已经有了。

如果看空方指出了看多方遗漏的风险，报告必须包含它，即使你最终不认为它是决定性的。

**压缩不得牺牲口径**：数字旁边的限定语（穿透覆盖了多少钱、字段缺失表示未知而不是 0、报告期可能落后一个季度）比字数重要。宁可少写一条依据，也不能把限定语省掉。

数据：
` + evidence + `

看多方的论证：
` + bull + `

看空方的反驳：
` + bear
}
