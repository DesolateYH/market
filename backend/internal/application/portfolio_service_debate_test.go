package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

// The service substitutes the default source config when everything is off, and
// the default turns quotes back on — so the test needs a provider rather than a
// config that pretends there is none.
type stubQuoteProvider struct{}

func (stubQuoteProvider) Quote(_ context.Context, code, _ string) (domain.AssetQuote, error) {
	return domain.AssetQuote{Code: code, Name: code, Source: "stub"}, nil
}

type stubStandardAnalyzer struct {
	report string
	calls  int
}

func (s *stubStandardAnalyzer) AnalyzePortfolio(context.Context, domain.PortfolioAnalysis, domain.AIConfig) (string, error) {
	s.calls++
	return s.report, nil
}

type stubDebateAnalyzer struct {
	transcript domain.DebateTranscript
	report     string
	err        error
	calls      int
}

func (s *stubDebateAnalyzer) Debate(_ context.Context, _ domain.PortfolioAnalysis, _ domain.AIConfig,
	onRound func(domain.DebateRound)) (domain.DebateTranscript, string, error) {
	s.calls++
	if onRound != nil {
		onRound(domain.DebateRoundBull)
	}
	return s.transcript, s.report, s.err
}

func debateCommand(mode domain.AnalysisMode) AnalyzePortfolioCommand {
	return AnalyzePortfolioCommand{
		Holdings: []domain.Holding{{Code: "110022", Amount: 10000}},
		AIConfig: domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "k", BaseURL: "http://x"},
		SourceConfig: domain.SourceConfig{
			MarketQuotesEnabled: false,
		},
		Mode: mode,
	}
}

func TestAnalyzeUsesTheDebateOnlyWhenAsked(t *testing.T) {
	standard := &stubStandardAnalyzer{report: "常规报告"}
	debate := &stubDebateAnalyzer{report: "辩论报告", transcript: domain.DebateTranscript{Bull: "多", Bear: "空"}}
	service := NewPortfolioService(PortfolioServiceArgs{MarketDataProvider: stubQuoteProvider{}, AIAnalyzer: standard, Debate: debate})

	plain, err := service.AnalyzePortfolio(context.Background(), debateCommand(""))
	if err != nil {
		t.Fatalf("AnalyzePortfolio: %v", err)
	}
	if debate.calls != 0 || plain.Report != "常规报告" {
		t.Fatalf("未指定模式时不应走辩论: calls=%d report=%q", debate.calls, plain.Report)
	}
	if plain.Mode != domain.AnalysisModeStandard {
		t.Fatalf("模式应记为 standard，得到 %q", plain.Mode)
	}

	deep, err := service.AnalyzePortfolio(context.Background(), debateCommand(domain.AnalysisModeDebate))
	if err != nil {
		t.Fatalf("AnalyzePortfolio: %v", err)
	}
	if debate.calls != 1 || deep.Report != "辩论报告" {
		t.Fatalf("指定辩论模式时应走辩论: calls=%d report=%q", debate.calls, deep.Report)
	}
	if deep.Mode != domain.AnalysisModeDebate || deep.Debate == nil || deep.Debate.Bear != "空" {
		t.Fatalf("辩论记录未带回: mode=%q debate=%+v", deep.Mode, deep.Debate)
	}
	if standard.calls != 1 {
		t.Fatalf("辩论成功时不应再调用常规分析，常规被调用 %d 次", standard.calls)
	}
}

// The reader asked for an analysis; the debate was how they hoped to get it, not
// what they asked for. A failed round degrades to the standard report — but the
// warning names the round, so "深度分析" is never silently downgraded.
func TestAnalyzeFallsBackToTheStandardReportWhenARoundFails(t *testing.T) {
	standard := &stubStandardAnalyzer{report: "常规报告"}
	debate := &stubDebateAnalyzer{err: errors.New("辩论看空反驳失败：上游 500")}
	service := NewPortfolioService(PortfolioServiceArgs{MarketDataProvider: stubQuoteProvider{}, AIAnalyzer: standard, Debate: debate})

	analysis, err := service.AnalyzePortfolio(context.Background(), debateCommand(domain.AnalysisModeDebate))
	if err != nil {
		t.Fatalf("辩论失败不应让整次分析失败: %v", err)
	}
	if analysis.Report != "常规报告" {
		t.Fatalf("应退回常规报告，得到 %q", analysis.Report)
	}
	if analysis.Mode != domain.AnalysisModeStandard {
		t.Fatalf("退回后模式应记为 standard，得到 %q", analysis.Mode)
	}
	var mentioned bool
	for _, warning := range analysis.Warnings {
		if strings.Contains(warning, "看空反驳") && strings.Contains(warning, "已退回常规分析") {
			mentioned = true
		}
	}
	if !mentioned {
		t.Fatalf("必须说明是哪一轮失败并已降级，得到 %v", analysis.Warnings)
	}
}

// Two rounds of argument survived the judge's failure. Keeping them costs
// nothing and they are the part a reader could not have written themselves.
func TestAnalyzeKeepsAPartialTranscriptAfterFallingBack(t *testing.T) {
	standard := &stubStandardAnalyzer{report: "常规报告"}
	debate := &stubDebateAnalyzer{
		transcript: domain.DebateTranscript{Bull: "多方论证", Bear: "空方反驳"},
		err:        errors.New("辩论裁决失败：上游超时"),
	}
	service := NewPortfolioService(PortfolioServiceArgs{MarketDataProvider: stubQuoteProvider{}, AIAnalyzer: standard, Debate: debate})

	analysis, err := service.AnalyzePortfolio(context.Background(), debateCommand(domain.AnalysisModeDebate))
	if err != nil {
		t.Fatalf("AnalyzePortfolio: %v", err)
	}
	if analysis.Debate == nil || analysis.Debate.Bull != "多方论证" {
		t.Fatalf("已完成的轮次应保留，得到 %+v", analysis.Debate)
	}
	if analysis.Report != "常规报告" {
		t.Fatalf("报告仍应来自常规分析，得到 %q", analysis.Report)
	}
}

func TestAnalyzeFallsBackWhenNoDebateAnalyzerIsConfigured(t *testing.T) {
	standard := &stubStandardAnalyzer{report: "常规报告"}
	service := NewPortfolioService(PortfolioServiceArgs{MarketDataProvider: stubQuoteProvider{}, AIAnalyzer: standard})

	analysis, err := service.AnalyzePortfolio(context.Background(), debateCommand(domain.AnalysisModeDebate))
	if err != nil {
		t.Fatalf("没有配置辩论器时不应失败: %v", err)
	}
	if analysis.Report != "常规报告" || analysis.Mode != domain.AnalysisModeStandard {
		t.Fatalf("应静默走常规分析: report=%q mode=%q", analysis.Report, analysis.Mode)
	}
}

func TestAnalyzeReportsDebateRoundsAsProgress(t *testing.T) {
	standard := &stubStandardAnalyzer{report: "常规报告"}
	debate := &stubDebateAnalyzer{report: "辩论报告"}
	service := NewPortfolioService(PortfolioServiceArgs{MarketDataProvider: stubQuoteProvider{}, AIAnalyzer: standard, Debate: debate})

	messages := []string{}
	command := debateCommand(domain.AnalysisModeDebate)
	command.OnProgress = func(p domain.AnalysisProgress) { messages = append(messages, p.Message) }

	if _, err := service.AnalyzePortfolio(context.Background(), command); err != nil {
		t.Fatalf("AnalyzePortfolio: %v", err)
	}
	// Three sequential model calls is long enough that a silent spinner reads as
	// a hang.
	if !slicesContain(messages, "AI 看多论证") {
		t.Fatalf("辩论轮次应作为进度播报，得到 %v", messages)
	}
}

func slicesContain(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
