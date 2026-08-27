package application

import (
	"context"
	"fmt"
	"log"

	"market-backend/internal/domain"
)

// AskAccountGenerator answers a question about the whole account (ai.AskAnswerer).
//
// A port of its own rather than a method on AskGenerator: widening that interface
// would break every double implementing it, and the two calls share nothing but the
// provider — one is handed one book's quotes and look-through, the other every
// book's money.
type AskAccountGenerator interface {
	AskAccount(ctx context.Context, acctCtx domain.AskAccountContext,
		history []domain.AskTurn, question string, config domain.AIConfig) (string, error)
}

// askAccountStreamer is the optional streaming half of AskAccountGenerator, for
// the same reason askStreamer is optional on AskGenerator.
type askAccountStreamer interface {
	AskAccountStream(ctx context.Context, acctCtx domain.AskAccountContext,
		history []domain.AskTurn, question string, config domain.AIConfig,
		onDelta func(string)) (string, error)
}

// AskAccountPortfolios lists every book the account owns, archived included
// (repository.PortfolioRepository).
type AskAccountPortfolios interface {
	List(ctx context.Context, userID string) ([]domain.Portfolio, error)
}

// AskAccountTrades reads the account's whole ledger (repository.TradeRepository).
type AskAccountTrades interface {
	ListByUser(ctx context.Context, userID string) ([]domain.Trade, error)
}

// AskAccount answers a question about the account as a whole.
//
// It exists because the assistant drawer is global while Ask is per book: 「我一共
// 赚了多少」、「我一共交了多少手续费」、「哪本账赚最多」 were all answered with 「这个
// 我还答不了」, which was true and useless.
//
// No quotes and no look-through, deliberately. Those are per-holding upstream calls,
// and an account-wide question is about money already recorded: the figures come out
// of the books and the ledger, so this call costs one model round trip and no
// network. A question that does need a quote belongs to Ask, on one book.
func (s *AskService) AskAccount(ctx context.Context, userID string, command AskCommand) (AskResult, error) {
	return s.AskAccountStream(ctx, userID, command, nil)
}

// AskAccountStream is AskAccount with the answer handed over as it is written.
func (s *AskService) AskAccountStream(ctx context.Context, userID string, command AskCommand,
	onDelta func(string)) (AskResult, error) {
	question, err := validateAskQuestion(command.Question)
	if err != nil {
		return AskResult{}, err
	}
	if s.accountGenerator == nil || s.allPortfolios == nil {
		return AskResult{}, fmt.Errorf("%w：本服务没有开启账户级问答", domain.ErrInvalidPortfolio)
	}

	aiConfig, err := s.config.GetAIConfig(ctx, userID)
	if err != nil {
		return AskResult{}, fmt.Errorf("ask account: load ai config: %w", err)
	}
	if err := aiConfig.Validate(); err != nil {
		return AskResult{}, err
	}

	// The books are the answer's floor. Without them there is no account to talk
	// about, so this failure ends the turn rather than producing an answer about an
	// account that reads as empty.
	books, err := s.allPortfolios.List(ctx, userID)
	if err != nil {
		return AskResult{}, err
	}

	input := domain.AskAccountInput{Books: books}
	switch {
	case s.accountTrades == nil:
		input.LedgerError = "本服务没有接入交易流水"
	default:
		trades, err := s.accountTrades.ListByUser(ctx, userID)
		if err != nil {
			// One half is missing, not the whole answer: holdings questions are still
			// answerable. The note is what stops the gap reading as a zero.
			log.Printf("ask account: ledger for %s: %v", userID, err)
			input.LedgerError = "读取交易流水出错"
		} else {
			input.Trades = trades
		}
	}

	acctCtx := domain.BuildAskAccountContext(input)
	answer, err := s.askAccountGenerator(ctx, acctCtx, toAITurns(command.History), question, aiConfig, onDelta)
	if err != nil {
		return AskResult{}, err
	}
	return AskResult{Answer: answer, ContextNotes: acctCtx.Notes}, nil
}

// askAccountGenerator calls the account generator, streaming where it can.
func (s *AskService) askAccountGenerator(ctx context.Context, acctCtx domain.AskAccountContext,
	history []domain.AskTurn, question string, config domain.AIConfig,
	onDelta func(string)) (string, error) {
	if streamer, ok := s.accountGenerator.(askAccountStreamer); ok {
		return streamer.AskAccountStream(ctx, acctCtx, history, question, config, onDelta)
	}
	answer, err := s.accountGenerator.AskAccount(ctx, acctCtx, history, question, config)
	if err == nil && answer != "" && onDelta != nil {
		onDelta(answer)
	}
	return answer, err
}
