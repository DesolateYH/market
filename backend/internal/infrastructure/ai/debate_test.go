package ai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type scriptedGenerator struct {
	responses []string
	errAt     int // 1-based round to fail at; 0 = never
	calls     []struct{ system, user string }
}

func (g *scriptedGenerator) GenerateText(_ context.Context, systemPrompt, userPrompt string, _ domain.AIConfig) (string, error) {
	g.calls = append(g.calls, struct{ system, user string }{systemPrompt, userPrompt})
	if g.errAt == len(g.calls) {
		return "", errors.New("上游 500")
	}
	if len(g.calls) <= len(g.responses) {
		return g.responses[len(g.calls)-1], nil
	}
	return "", nil
}

func debateAnalysis() domain.PortfolioAnalysis {
	return domain.PortfolioAnalysis{
		Holdings: []domain.AnalyzedHolding{
			{Code: "110022", Amount: 10000, Quote: domain.AssetQuote{Code: "110022", Name: "易方达消费"}},
		},
	}
}

func TestDebateRunsThreeRoundsInOrder(t *testing.T) {
	gen := &scriptedGenerator{responses: []string{"看多论证", "看空反驳", "# 最终报告"}}
	rounds := []domain.DebateRound{}

	transcript, report, err := NewDebateAnalyzerWithGenerator(gen).
		Debate(context.Background(), debateAnalysis(), domain.AIConfig{}, func(r domain.DebateRound) {
			rounds = append(rounds, r)
		})
	if err != nil {
		t.Fatalf("Debate: %v", err)
	}
	if len(gen.calls) != 3 {
		t.Fatalf("期望三轮调用，得到 %d", len(gen.calls))
	}
	if transcript.Bull != "看多论证" || transcript.Bear != "看空反驳" || report != "# 最终报告" {
		t.Fatalf("三轮产出未各归其位: %+v report=%q", transcript, report)
	}
	want := []domain.DebateRound{domain.DebateRoundBull, domain.DebateRoundBear, domain.DebateRoundJudge}
	for i := range want {
		if rounds[i] != want[i] {
			t.Fatalf("阶段回调顺序期望 %v，得到 %v", want, rounds)
		}
	}
}

// The rebuttal is only a rebuttal if it has read what it is rebutting. Handing
// the bear the same evidence without the bull's argument produces two
// independent monologues, which is not a debate.
func TestDebateGivesTheBearTheBullsArgument(t *testing.T) {
	gen := &scriptedGenerator{responses: []string{"茅台估值已回到十年中位", "反驳", "报告"}}

	if _, _, err := NewDebateAnalyzerWithGenerator(gen).
		Debate(context.Background(), debateAnalysis(), domain.AIConfig{}, nil); err != nil {
		t.Fatalf("Debate: %v", err)
	}
	if !strings.Contains(gen.calls[1].user, "茅台估值已回到十年中位") {
		t.Fatal("看空方的提示词里必须带上看多方的论证")
	}
}

// Without this the judge restates the bull case and appends the bear case as a
// 风险提示 paragraph — the single-voice report with extra steps.
func TestDebateJudgeMustEngageWithBothSides(t *testing.T) {
	gen := &scriptedGenerator{responses: []string{"多方观点A", "空方观点B", "报告"}}

	if _, _, err := NewDebateAnalyzerWithGenerator(gen).
		Debate(context.Background(), debateAnalysis(), domain.AIConfig{}, nil); err != nil {
		t.Fatalf("Debate: %v", err)
	}
	judge := gen.calls[2].user
	if !strings.Contains(judge, "多方观点A") || !strings.Contains(judge, "空方观点B") {
		t.Fatal("裁决方必须同时拿到双方论证")
	}
	for _, needle := range []string{
		"分歧点", // 报告必须显式呈现分歧，而不是抹平
		"每个结论都要同时提到双方的相关论点", // 否则退化成单向叙事
		"双方都认同的结论单独列出",      // 无分歧的结论可信度更高，值得单列
		"即使你最终不认为它是决定性的",    // 反方指出的遗漏风险不得被裁掉
	} {
		if !strings.Contains(judge, needle) {
			t.Fatalf("裁决提示词缺少约束 %q", needle)
		}
	}
}

// The deep report was the longest thing in the app — seven sections, no length
// bound — and it is rendered by the same panel as the standard one, which folds
// everything from the first ## down. Same contract, or the conclusion of a deep
// analysis is the one nobody sees.
func TestDebateJudgeReportLeadsWithTheConclusion(t *testing.T) {
	gen := &scriptedGenerator{responses: []string{"多方观点A", "空方观点B", "报告"}}

	if _, _, err := NewDebateAnalyzerWithGenerator(gen).
		Debate(context.Background(), debateAnalysis(), domain.AIConfig{}, nil); err != nil {
		t.Fatalf("Debate: %v", err)
	}
	judge := gen.calls[2].user
	for _, needle := range []string{
		"必须在任何 ## 标题之前", // 前端就是从第一个 ## 开始折的
		"必须带数字与口径",     // 没有数字的依据不构成依据
		"压缩不得牺牲口径",     // 限字不得先牺牲掉限定语
	} {
		if !strings.Contains(judge, needle) {
			t.Fatalf("裁决提示词缺少报告形状约束 %q:\n%s", needle, judge)
		}
	}
	if strings.Contains(judge, "固定免责声明") {
		t.Fatalf("裁决提示词仍在要求模型写免责声明:\n%s", judge)
	}
}

// A bull with no incentive to concede will manufacture a positive case for
// anything, and the bear's rebuttal then lands on an argument nobody holds.
func TestDebateAllowsTheBullToConcede(t *testing.T) {
	gen := &scriptedGenerator{responses: []string{"a", "b", "c"}}
	if _, _, err := NewDebateAnalyzerWithGenerator(gen).
		Debate(context.Background(), debateAnalysis(), domain.AIConfig{}, nil); err != nil {
		t.Fatalf("Debate: %v", err)
	}
	if !strings.Contains(gen.calls[0].user, "该持仓没有可支持的正面证据") {
		t.Fatal("看多方必须被允许承认找不到正面证据")
	}
	if !strings.Contains(gen.calls[1].user, "这条成立") {
		t.Fatal("看空方必须被允许承认对方某条论据成立，否则裁决方分不清真假分歧")
	}
}

func TestDebateForbidsInventedEvidenceInEveryRound(t *testing.T) {
	gen := &scriptedGenerator{responses: []string{"a", "b", "c"}}
	if _, _, err := NewDebateAnalyzerWithGenerator(gen).
		Debate(context.Background(), debateAnalysis(), domain.AIConfig{}, nil); err != nil {
		t.Fatalf("Debate: %v", err)
	}
	for i, call := range gen.calls {
		if !strings.Contains(call.system, "绝不编造") {
			t.Fatalf("第 %d 轮的系统提示词缺少禁止编造的约束", i+1)
		}
	}
}

func TestDebateNamesTheRoundThatFailed(t *testing.T) {
	for round, failAt := range map[domain.DebateRound]int{
		domain.DebateRoundBull:  1,
		domain.DebateRoundBear:  2,
		domain.DebateRoundJudge: 3,
	} {
		gen := &scriptedGenerator{responses: []string{"a", "b", "c"}, errAt: failAt}
		_, _, err := NewDebateAnalyzerWithGenerator(gen).
			Debate(context.Background(), debateAnalysis(), domain.AIConfig{}, nil)
		if err == nil {
			t.Fatalf("第 %d 轮失败时应报错", failAt)
		}
		var roundErr *DebateRoundError
		if !errors.As(err, &roundErr) {
			t.Fatalf("错误应带上是哪一轮失败的，得到 %v", err)
		}
		if roundErr.Round != round {
			t.Fatalf("期望 %s 轮失败，得到 %s", round, roundErr.Round)
		}
		if !strings.Contains(err.Error(), round.Label()) {
			t.Fatalf("错误文案应含中文轮次名，得到 %q", err.Error())
		}
	}
}

// Two rounds of argument are worth keeping even when the judge never answered:
// they are the part the reader could not have written themselves.
func TestDebateKeepsTheTranscriptWhenOnlyTheJudgeFails(t *testing.T) {
	gen := &scriptedGenerator{responses: []string{"多方", "空方", ""}, errAt: 3}

	transcript, report, err := NewDebateAnalyzerWithGenerator(gen).
		Debate(context.Background(), debateAnalysis(), domain.AIConfig{}, nil)
	if err == nil {
		t.Fatal("裁决失败应报错")
	}
	if report != "" {
		t.Fatalf("裁决失败时不应有报告，得到 %q", report)
	}
	if transcript.Bull != "多方" || transcript.Bear != "空方" {
		t.Fatalf("已完成的两轮应保留，得到 %+v", transcript)
	}
}

func TestDebateTrimsWhitespaceFromEachRound(t *testing.T) {
	gen := &scriptedGenerator{responses: []string{"  多方  \n", "\n空方\n", "\n# 报告\n"}}
	transcript, report, err := NewDebateAnalyzerWithGenerator(gen).
		Debate(context.Background(), debateAnalysis(), domain.AIConfig{}, nil)
	if err != nil {
		t.Fatalf("Debate: %v", err)
	}
	if transcript.Bull != "多方" || transcript.Bear != "空方" || report != "# 报告" {
		t.Fatalf("首尾空白未清理: %+v report=%q", transcript, report)
	}
}
