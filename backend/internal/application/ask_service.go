package application

import (
	"context"
	"fmt"
	"strings"

	"market-backend/internal/domain"
)

const (
	// MaxAskQuestionRunes bounds one question. Anything longer is a pasted
	// document, and the context it would displace is the part that makes the
	// answer trustworthy.
	MaxAskQuestionRunes = 500
	// MaxAskHistoryTurns is how much conversation rides along. Six exchanges is
	// enough for follow-ups ("那第二个呢") without the snapshot losing its place
	// at the front of the prompt.
	MaxAskHistoryTurns = 6
	// maxAskNewsTitles bounds the headline list.
	maxAskNewsTitles = 10
)

// AskGenerator answers one question against a portfolio snapshot (ai.AskAnswerer).
type AskGenerator interface {
	Ask(ctx context.Context, askCtx domain.AskContext, history []domain.AskTurn, question string, config domain.AIConfig) (string, error)
}

// askStreamer is the optional streaming half of AskGenerator.
//
// A type assertion rather than a second method on AskGenerator: that interface
// has stubs across several test files, none of which needs streaming, and a
// generator that answers all at once is not broken.
type askStreamer interface {
	AskStream(ctx context.Context, askCtx domain.AskContext, history []domain.AskTurn,
		question string, config domain.AIConfig, onDelta func(string)) (string, error)
}

// askThoughtStreamer is the optional half of askStreamer that can also hand
// over the model's reasoning as it writes it. Separate from askStreamer for the
// same reason that one is separate from AskGenerator: only the ask panel wants
// reasoning surfaced, and every other caller must keep working against a
// generator that never implements this.
type askThoughtStreamer interface {
	AskStreamWithThought(ctx context.Context, askCtx domain.AskContext, history []domain.AskTurn,
		question string, config domain.AIConfig, onDelta func(string), onThought func(string)) (string, error)
}

// AskNews yields recent headlines mentioning the user's holdings.
type AskNews interface {
	ListRelevantFor(ctx context.Context, userID, portfolioID string, limit int) ([]domain.NewsItem, error)
}

// AskVerdicts yields the latest structured judgements for the account.
type AskVerdicts interface {
	ListByCode(ctx context.Context, userID, code string, limit int) ([]domain.Verdict, error)
}

type AskServiceArgs struct {
	Portfolios  LookThroughPortfolios
	Quotes      MarketDataProvider
	LookThrough HoldingsLookThrough
	Config      ConfigSource
	Generator   AskGenerator
	News        AskNews
	Verdicts    AskVerdicts
	// The account scope. Optional: a build without them answers per book and says
	// so, rather than refusing to start.
	AccountGenerator AskAccountGenerator
	AllPortfolios    AskAccountPortfolios
	AccountTrades    AskAccountTrades
}

// AskService answers questions about one portfolio from a server-assembled
// snapshot.
type AskService struct {
	portfolios  LookThroughPortfolios
	quotes      MarketDataProvider
	lookThrough HoldingsLookThrough
	config      ConfigSource
	generator   AskGenerator
	news        AskNews
	verdicts    AskVerdicts

	accountGenerator AskAccountGenerator
	allPortfolios    AskAccountPortfolios
	accountTrades    AskAccountTrades
}

func NewAskService(args AskServiceArgs) *AskService {
	return &AskService{
		portfolios:  args.Portfolios,
		quotes:      args.Quotes,
		lookThrough: args.LookThrough,
		config:      args.Config,
		generator:   args.Generator,
		news:        args.News,
		verdicts:    args.Verdicts,

		accountGenerator: args.AccountGenerator,
		allPortfolios:    args.AllPortfolios,
		accountTrades:    args.AccountTrades,
	}
}

// AskCommand is one question plus the conversation so far.
type AskCommand struct {
	PortfolioID string    `json:"-"`
	Question    string    `json:"question"`
	History     []AskTurn `json:"history"`
}

// AskTurn mirrors domain.AskTurn at the API boundary.
type AskTurn struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// AskResult is the answer plus what the model was allowed to see.
type AskResult struct {
	Answer string `json:"answer"`
	// ContextNotes are the caveats attached to the snapshot. They are returned so
	// the UI can show what the answer was and was not able to draw on — an answer
	// built from a portfolio with no quotes should not look like one built from a
	// complete picture.
	ContextNotes []string `json:"context_notes"`
}

// validateAskQuestion bounds one question, whatever its scope. Shared so the two
// entry points cannot drift into different limits for the same input box.
func validateAskQuestion(raw string) (string, error) {
	question := strings.TrimSpace(raw)
	if question == "" {
		return "", fmt.Errorf("%w：请输入问题", domain.ErrInvalidPortfolio)
	}
	if len([]rune(question)) > MaxAskQuestionRunes {
		return "", fmt.Errorf("%w：问题不能超过 %d 个字符", domain.ErrInvalidPortfolio, MaxAskQuestionRunes)
	}
	return question, nil
}

// Ask assembles the snapshot and answers.
func (s *AskService) Ask(ctx context.Context, userID string, command AskCommand) (AskResult, error) {
	return s.AskStream(ctx, userID, command, nil)
}

// AskStream is Ask with the answer handed over as the model writes it. onDelta
// may be nil, which is the non-streaming path every scheduled caller takes.
func (s *AskService) AskStream(ctx context.Context, userID string, command AskCommand,
	onDelta func(string)) (AskResult, error) {
	question, err := validateAskQuestion(command.Question)
	if err != nil {
		return AskResult{}, err
	}

	portfolio, err := s.portfolios.Get(ctx, userID, command.PortfolioID)
	if err != nil {
		return AskResult{}, err
	}
	aiConfig, err := s.config.GetAIConfig(ctx, userID)
	if err != nil {
		return AskResult{}, fmt.Errorf("ask: load ai config: %w", err)
	}
	if err := aiConfig.Validate(); err != nil {
		return AskResult{}, err
	}

	askCtx := s.buildContext(ctx, userID, command.PortfolioID, portfolio)
	answer, err := s.askGenerator(ctx, askCtx, toAITurns(command.History), question, aiConfig, onDelta)
	if err != nil {
		return AskResult{}, err
	}
	return AskResult{Answer: answer, ContextNotes: askCtx.Notes}, nil
}

// askGenerator calls the generator, streaming where it can.
func (s *AskService) askGenerator(ctx context.Context, askCtx domain.AskContext,
	history []domain.AskTurn, question string, config domain.AIConfig,
	onDelta func(string)) (string, error) {
	if streamer, ok := s.generator.(askStreamer); ok {
		return streamer.AskStream(ctx, askCtx, history, question, config, onDelta)
	}
	answer, err := s.generator.Ask(ctx, askCtx, history, question, config)
	if err == nil && answer != "" && onDelta != nil {
		onDelta(answer)
	}
	return answer, err
}

// AskStreamWithThought is AskStream plus onThought, for the one caller (the ask
// panel) that also wants the model's reasoning surfaced as it is written.
func (s *AskService) AskStreamWithThought(ctx context.Context, userID string, command AskCommand,
	onDelta func(string), onThought func(string)) (AskResult, error) {
	question, err := validateAskQuestion(command.Question)
	if err != nil {
		return AskResult{}, err
	}

	portfolio, err := s.portfolios.Get(ctx, userID, command.PortfolioID)
	if err != nil {
		return AskResult{}, err
	}
	aiConfig, err := s.config.GetAIConfig(ctx, userID)
	if err != nil {
		return AskResult{}, fmt.Errorf("ask: load ai config: %w", err)
	}
	if err := aiConfig.Validate(); err != nil {
		return AskResult{}, err
	}

	askCtx := s.buildContext(ctx, userID, command.PortfolioID, portfolio)
	history := toAITurns(command.History)
	var answer string
	if streamer, ok := s.generator.(askThoughtStreamer); ok {
		answer, err = streamer.AskStreamWithThought(ctx, askCtx, history, question, aiConfig, onDelta, onThought)
	} else {
		answer, err = s.askGenerator(ctx, askCtx, history, question, aiConfig, onDelta)
	}
	if err != nil {
		return AskResult{}, err
	}
	return AskResult{Answer: answer, ContextNotes: askCtx.Notes}, nil
}

func (s *AskService) buildContext(ctx context.Context, userID, portfolioID string, portfolio domain.Portfolio) domain.AskContext {
	askCtx := domain.AskContext{
		PortfolioName: portfolio.Name,
		CashAmount:    portfolio.CashAmount,
		Notes:         []string{},
	}

	total := 0.0
	for _, holding := range portfolio.Holdings {
		total += holding.Amount
	}
	askCtx.Summary = domain.PortfolioSummary{TotalAmount: total, HoldingsCount: len(portfolio.Holdings)}

	missingQuotes := []string{}
	for _, holding := range portfolio.Holdings {
		analyzed := domain.AnalyzedHolding{Code: holding.Code, Amount: holding.Amount}
		if total > 0 {
			analyzed.Allocation = holding.Amount / total
		}
		if s.quotes != nil {
			quote, err := s.quotes.Quote(ctx, holding.Code, "")
			if err != nil {
				missingQuotes = append(missingQuotes, holding.Code)
				quote = domain.AssetQuote{Code: holding.Code, Name: holding.Name}
			}
			analyzed.Quote = quote
		} else {
			analyzed.Quote = domain.AssetQuote{Code: holding.Code, Name: holding.Name}
		}
		askCtx.Holdings = append(askCtx.Holdings, analyzed)
	}
	if len(missingQuotes) > 0 {
		// Named rather than counted: "3 只取不到行情" leaves the reader unable to
		// tell whether the one they asked about was among them.
		askCtx.Notes = append(askCtx.Notes,
			fmt.Sprintf("以下持仓这次取不到行情，相关问题无法回答：%s", strings.Join(missingQuotes, "、")))
	}

	if s.lookThrough != nil {
		result := s.lookThrough.LookThroughHoldings(ctx, portfolio.Holdings)
		if result.HasEvidence() {
			askCtx.LookThrough = &result
			askCtx.Notes = append(askCtx.Notes, fmt.Sprintf(
				"穿透数据来自各基金已披露的十大重仓（最早报告期 %s），合计覆盖对应基金净值的 %.1f%%；其余仓位看不到",
				result.OldestReportDate, result.WeightedCoveragePct))
		} else {
			askCtx.Notes = append(askCtx.Notes, "本次没有可用的基金持仓穿透数据，关于底层个股与行业暴露的问题无法回答")
		}
	}

	if s.verdicts != nil {
		for _, holding := range portfolio.Holdings {
			verdicts, err := s.verdicts.ListByCode(ctx, userID, holding.Code, 1)
			if err != nil || len(verdicts) == 0 {
				continue
			}
			askCtx.LatestVerdicts = append(askCtx.LatestVerdicts, verdicts[0])
		}
	}

	if s.news != nil {
		items, err := s.news.ListRelevantFor(ctx, userID, portfolioID, maxAskNewsTitles)
		if err == nil {
			for _, item := range items {
				askCtx.RelevantNews = append(askCtx.RelevantNews, item.Title)
			}
		}
		if len(askCtx.RelevantNews) == 0 {
			askCtx.Notes = append(askCtx.Notes, "最近一周没有抓到提及本组合标的的资讯")
		}
	}

	return askCtx
}

// toAITurns keeps the most recent turns and drops the oldest. The snapshot has
// to stay at the front of the prompt; an unbounded transcript would push it out.
func toAITurns(history []AskTurn) []domain.AskTurn {
	if len(history) > MaxAskHistoryTurns {
		history = history[len(history)-MaxAskHistoryTurns:]
	}
	turns := make([]domain.AskTurn, 0, len(history))
	for _, turn := range history {
		question := strings.TrimSpace(turn.Question)
		answer := strings.TrimSpace(turn.Answer)
		if question == "" || answer == "" {
			continue
		}
		turns = append(turns, domain.AskTurn{Question: question, Answer: answer})
	}
	return turns
}
