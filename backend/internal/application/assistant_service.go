package application

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"market-backend/internal/domain"
)

// MaxAssistantMessageRunes bounds one message, for the same reason the ask panel
// bounds a question: anything longer is a pasted document, and it would displace the
// index that makes the routing decision possible.
const MaxAssistantMessageRunes = 500

// MaxAssistantHistoryTurns is how much conversation rides along. Same figure as the
// ask panel it replaces.
const MaxAssistantHistoryTurns = 6

// AssistantAsk answers a read-only question about one book (AskService).
type AssistantAsk interface {
	Ask(ctx context.Context, userID string, cmd AskCommand) (AskResult, error)
}

// AssistantAskAccount answers a read-only question about the whole account
// (AskService). A port of its own rather than a second method on AssistantAsk, so a
// build without it degrades this one capability instead of failing to compile every
// double that implements the first.
type AssistantAskAccount interface {
	AskAccount(ctx context.Context, userID string, cmd AskCommand) (AskResult, error)
}

// AssistantServiceArgs wires the assistant. Every port is optional: a service
// missing one degrades that capability rather than refusing to start.
type AssistantServiceArgs struct {
	Portfolios AssistantPortfolios
	Watchlists AssistantWatchlists
	Alerts     AssistantAlerts
	Router     AssistantRouterPort
	Extractors AssistantExtractors
	Ask        AssistantAsk
	AskAccount AssistantAskAccount
	Config     ConfigSource
	// Ledger is read-only, for the duplicate warning. Optional: without it a
	// proposal simply carries no warning.
	Ledger AssistantLedgerReader
	// The four writers. Each is the same service the corresponding form calls, which
	// is what makes 「the assistant has no write path of its own」 true.
	Trades          AssistantTrades
	BookWriter      AssistantBookWriter
	WatchlistWriter AssistantWatchlistWriter
	AlertWriter     AssistantAlertWriter
	// The image path. Screenshots reuse the recognition that already exists; Vision
	// reads a settlement note, which is a different picture entirely.
	Screenshots AssistantScreenshotQueue
	Vision      AssistantVisionPort
	// Now is injectable so 「昨天」 resolves against a fixed date in tests.
	Now func() time.Time
}

// AssistantService turns a message into proposals, and applies the ones the user
// confirms. It owns no write path of its own — see assistant_apply.go.
type AssistantService struct {
	portfolios AssistantPortfolios
	watchlists AssistantWatchlists
	alerts     AssistantAlerts
	router     AssistantRouterPort
	extractors AssistantExtractors
	ask        AssistantAsk
	askAccount AssistantAskAccount
	config     ConfigSource

	ledger          AssistantLedgerReader
	trades          AssistantTrades
	bookWriter      AssistantBookWriter
	watchlistWriter AssistantWatchlistWriter
	alertWriter     AssistantAlertWriter

	screenshots AssistantScreenshotQueue
	vision      AssistantVisionPort

	now func() time.Time
}

func NewAssistantService(args AssistantServiceArgs) *AssistantService {
	now := args.Now
	if now == nil {
		now = time.Now
	}
	return &AssistantService{
		portfolios: args.Portfolios,
		watchlists: args.Watchlists,
		alerts:     args.Alerts,
		router:     args.Router,
		extractors: args.Extractors,
		ask:        args.Ask,
		askAccount: args.AskAccount,
		config:     args.Config,

		ledger:          args.Ledger,
		trades:          args.Trades,
		bookWriter:      args.BookWriter,
		watchlistWriter: args.WatchlistWriter,
		alertWriter:     args.AlertWriter,

		screenshots: args.Screenshots,
		vision:      args.Vision,

		now: now,
	}
}

// AssistantTurnCommand is one message from the drawer.
type AssistantTurnCommand struct {
	Message string `json:"message"`
	// CurrentPortfolioID is the book the user is looking at, which is the best
	// available guess and still only a hint — the router may override or clear it.
	CurrentPortfolioID string                 `json:"portfolio_id"`
	History            []AssistantTurnMessage `json:"history"`
}

// AssistantTurnResult is what the drawer renders.
type AssistantTurnResult struct {
	Reply     string            `json:"reply"`
	Proposals []domain.Proposal `json:"proposals"`
	// TaskID is set when the turn started a recognition task.
	TaskID string `json:"task_id,omitempty"`
	// ImportID is the recognition the drawer collects once TaskID succeeds.
	ImportID string `json:"import_id,omitempty"`
}

// Turn classifies one message and produces whatever it is asking for.
//
// The failure taxonomy is the point. A provider that is down returns an error, which
// the handler turns into an upstream failure the user can retry; output that cannot be
// parsed returns a normal result carrying an explanation, because the conversation is
// still fine and only this turn was wasted. Collapsing the two would make a dead
// provider look like a user who cannot express themselves.
func (s *AssistantService) Turn(
	ctx context.Context, userID string, cmd AssistantTurnCommand,
) (AssistantTurnResult, error) {
	return s.TurnStream(ctx, userID, cmd, nil)
}

// TurnStream is Turn with the answer handed over as the model writes it.
//
// Only the two question intents have prose to stream; a proposal intent produces
// cards, so onDelta is not passed down those branches at all. The router call
// itself never streams — it is a classifier answering in JSON, and its wait is
// the silent stretch the reader sees before the first word.
func (s *AssistantService) TurnStream(
	ctx context.Context, userID string, cmd AssistantTurnCommand, onDelta func(string),
) (AssistantTurnResult, error) {
	message := strings.TrimSpace(cmd.Message)
	if message == "" {
		return AssistantTurnResult{}, fmt.Errorf("%w：请输入内容", domain.ErrInvalidPortfolio)
	}
	if len([]rune(message)) > MaxAssistantMessageRunes {
		return AssistantTurnResult{}, fmt.Errorf("%w：一次最多 %d 个字符",
			domain.ErrInvalidPortfolio, MaxAssistantMessageRunes)
	}
	if s.router == nil {
		return AssistantTurnResult{}, fmt.Errorf("%w：本服务未启用 AI 助手", domain.ErrInvalidPortfolio)
	}

	aiConfig, err := s.aiConfig(ctx, userID)
	if err != nil {
		return AssistantTurnResult{}, err
	}
	index := s.buildIndex(ctx, userID)
	history := s.trimHistory(cmd.History)

	route, err := s.router.Route(ctx, AssistantRouteRequest{
		Message:            message,
		CurrentPortfolioID: cmd.CurrentPortfolioID,
		Index:              index,
		History:            history,
	}, aiConfig)
	if err != nil {
		return AssistantTurnResult{}, err
	}

	if route.Intent == IntentAsk {
		return s.answer(ctx, userID, message, route, index, history, onDelta)
	}
	if route.Intent == IntentAskAccount {
		return s.answerAccount(ctx, userID, message, history, onDelta)
	}
	if route.Intent == IntentUnknown || route.Intent == IntentImportHoldings {
		reply := route.Reply
		if reply == "" {
			reply = "没读懂这句话想做什么，能说得再具体一点吗？"
		}
		if route.Intent == IntentImportHoldings {
			reply = "要从截图导入持仓的话，用下面的图片按钮把截图发给我。"
		}
		return AssistantTurnResult{Reply: reply, Proposals: []domain.Proposal{}}, nil
	}

	book := s.book(ctx, userID, route.PortfolioID)
	extractReq := AssistantExtractRequest{
		Message: message, UserID: userID, Book: book, Index: index, History: history,
		Today: s.today(),
	}
	proposals, err := s.extract(ctx, route.Intent, extractReq, aiConfig)
	if err != nil || len(proposals) == 0 {
		// Extraction failed to parse, or the model found nothing to propose. The
		// conversation is fine; only this turn was wasted.
		return AssistantTurnResult{
			Reply:     "这句话我没读成一条能确认的改动，换个说法再试试？",
			Proposals: []domain.Proposal{},
		}, nil
	}
	for i := range proposals {
		proposals[i].PortfolioID = route.PortfolioID
		proposals[i].Summary = "我理解成：" + proposals[i].Kind.Label()
		proposals[i].Problems = domain.ValidateProposal(proposals[i], book, s.now())
	}
	s.markDuplicateTrades(ctx, userID, route.PortfolioID, proposals)
	reply := ""
	if len(proposals) > 1 {
		// Otherwise a sentence naming three trades comes back as three cards with
		// nothing saying that all three came from it.
		reply = fmt.Sprintf("从这句话里读到 %d 笔，逐笔确认一下。", len(proposals))
	}
	return AssistantTurnResult{Reply: reply, Proposals: proposals}, nil
}

// aiConfig reads the account's own AI configuration. Per-user, because that is how
// this app stores it: a shared one would let one account spend another's quota.
func (s *AssistantService) aiConfig(ctx context.Context, userID string) (domain.AIConfig, error) {
	if s.config == nil {
		return domain.AIConfig{}, fmt.Errorf("%w：本服务未启用 AI 助手", domain.ErrInvalidPortfolio)
	}
	config, err := s.config.GetAIConfig(ctx, userID)
	if err != nil {
		return domain.AIConfig{}, err
	}
	// Validated here, as AskService does, so an account with no AI configured gets
	// 「AI 配置无效：缺少 API Key」 rather than a 500 from the first provider call. A
	// generic server error reads as a bug in the app rather than a setting to fill in.
	if err := config.Validate(); err != nil {
		return domain.AIConfig{}, err
	}
	return config, nil
}

// today is the exchange calendar day, so 「昨天」 resolves against the market's
// clock rather than the container's.
func (s *AssistantService) today() string {
	return s.now().In(marketLocation()).Format("2006-01-02")
}

// trimHistory keeps the most recent exchanges. Older ones would push the account
// index out of the front of the prompt, which is what the routing decision needs.
func (s *AssistantService) trimHistory(history []AssistantTurnMessage) []AssistantTurnMessage {
	if len(history) > MaxAssistantHistoryTurns*2 {
		return history[len(history)-MaxAssistantHistoryTurns*2:]
	}
	return history
}

// extract dispatches to the intent's own extractor and wraps the payloads.
//
// A slice because one sentence can name several trades, and dropping the ones after
// the first was silent: the user confirmed a card believing both rows were recorded.
// The other three intents each carry their own list inside one payload, so they stay
// one proposal.
func (s *AssistantService) extract(
	ctx context.Context, intent AssistantIntent, req AssistantExtractRequest, config domain.AIConfig,
) ([]domain.Proposal, error) {
	if s.extractors == nil {
		return nil, fmt.Errorf("assistant: no extractors wired")
	}
	switch intent {
	case IntentAddTrade:
		payloads, err := s.extractors.Trade(ctx, req, config)
		if err != nil {
			return nil, err
		}
		proposals := make([]domain.Proposal, 0, len(payloads))
		for i := range payloads {
			trade := payloads[i]
			proposals = append(proposals, domain.Proposal{Kind: domain.ProposalAddTrade, Trade: &trade})
		}
		return proposals, nil
	case IntentPatchHoldings:
		payload, err := s.extractors.Holdings(ctx, req, config)
		if err != nil {
			return nil, err
		}
		return []domain.Proposal{{Kind: domain.ProposalPatchHoldings, Holdings: &payload}}, nil
	case IntentWatchlistAdd:
		payload, err := s.extractors.Watchlist(ctx, req, config)
		if err != nil {
			return nil, err
		}
		return []domain.Proposal{{Kind: domain.ProposalWatchlistAdd, Watchlist: &payload}}, nil
	case IntentCreateAlert:
		payload, err := s.extractors.Alert(ctx, req, config)
		if err != nil {
			return nil, err
		}
		// The rule needs its book before ValidateAlertRule will accept it.
		payload.Rule.PortfolioID = req.Book.ID
		return []domain.Proposal{{Kind: domain.ProposalCreateAlert, Alert: &payload}}, nil
	case IntentPatchAlert:
		payload, err := s.extractors.AlertPatch(ctx, req, config)
		if err != nil {
			return nil, err
		}
		// Before/after comes from the server, not the model: the card shows what the
		// rule says now, and a model asked to recall that would state it from the
		// index at best and invent it at worst.
		s.fillAlertPatchBefore(ctx, req, &payload)
		return []domain.Proposal{{Kind: domain.ProposalPatchAlert, AlertPatch: &payload}}, nil
	}
	return nil, fmt.Errorf("assistant: no extractor for intent %q", intent)
}

// answer routes a question to the existing per-portfolio ask service.
//
// Still one portfolio at a time: AskService builds its context per portfolio, so an
// account-wide question has nothing to be answered from.
func (s *AssistantService) answer(
	ctx context.Context, userID, message string, route AssistantRoute,
	index AssistantIndex, history []AssistantTurnMessage, onDelta func(string),
) (AssistantTurnResult, error) {
	if s.ask == nil {
		return AssistantTurnResult{Reply: "本服务没有开启问答。", Proposals: []domain.Proposal{}}, nil
	}

	portfolioID := route.PortfolioID
	// One live portfolio means there is nothing to guess at, and the server is
	// already holding the answer. The rule that a model must not pick a portfolio
	// exists to protect writes — money recorded against the wrong account — and
	// this is a read. Refusing here would be asking a question we know the answer
	// to. Which one was used is disclosed below rather than assumed silently.
	usedOnly := ""
	if portfolioID == "" && len(index.Books) == 1 {
		portfolioID = index.Books[0].ID
		usedOnly = index.Books[0].Name
	}
	if portfolioID == "" {
		return AssistantTurnResult{Reply: whichPortfolioReply(len(index.Books)), Proposals: []domain.Proposal{}}, nil
	}

	result, err := s.askBook(ctx, userID, AskCommand{
		PortfolioID: portfolioID, Question: message, History: askTurnsFrom(history),
	}, onDelta)
	if err != nil {
		return AssistantTurnResult{}, err
	}
	// The notes are appended after the model is done, so they reach the reader
	// only in the final result — never as a delta. The drawer replaces its
	// streaming buffer with this reply on done, so they land exactly once.
	reply := result.Answer
	notes := result.ContextNotes
	if usedOnly != "" {
		// Rides the same channel the snapshot's caveats use, because it is the same
		// kind of fact: what this answer rests on.
		notes = append([]string{"按「" + usedOnly + "」回答，这是你唯一在用的组合"}, notes...)
	}
	if len(notes) > 0 {
		reply += "\n\n（" + strings.Join(notes, "；") + "）"
	}
	return AssistantTurnResult{Reply: reply, Proposals: []domain.Proposal{}}, nil
}

// fillAlertPatchBefore reads the rule as it stands so the card can show
// before/after, the way every other write in this app does.
//
// Best effort: a rule that cannot be read leaves the before fields empty, and the
// card then shows only what it is changing to. Apply re-reads the rule anyway, so
// nothing here is load-bearing for correctness.
func (s *AssistantService) fillAlertPatchBefore(
	ctx context.Context, req AssistantExtractRequest, patch *domain.AlertPatchProposal,
) {
	if patch.RuleID == "" {
		return
	}
	for _, rule := range req.Index.AlertRules {
		if rule.ID != patch.RuleID {
			continue
		}
		enabled := rule.Enabled
		patch.BeforeEnabled = &enabled
		if patch.RuleName == "" {
			patch.RuleName = rule.Name
		}
		break
	}
	if s.alerts == nil || patch.Threshold == nil {
		return
	}
	// Only the threshold needs the rule itself; the index carries the rest.
	rules, err := s.alerts.ListRules(ctx, req.UserID, "")
	if err != nil {
		return
	}
	for _, rule := range rules {
		if rule.ID == patch.RuleID {
			before := rule.Threshold
			patch.BeforeThreshold = &before
			return
		}
	}
}

// AssistantLedgerReader reads one book's ledger (repository.TradeRepository).
//
// Read-only and separate from AssistantTrades: every write still goes through the
// service a form calls, and this port exists only so a proposal can say 「this book
// already has a row exactly like it」 before anyone confirms.
type AssistantLedgerReader interface {
	ListByPortfolio(ctx context.Context, userID, portfolioID string) ([]domain.Trade, error)
}

// markDuplicateTrades warns about rows the ledger already has, and about two
// identical rows in the same turn.
//
// The CSV importer has warned about this since it shipped, on the grounds that
// re-uploading a file is the easiest mistake to make and a doubled ledger still
// looks internally consistent. Saying the same sentence twice, or sending the same
// settlement screenshot twice, is easier still — and the assistant had nothing.
//
// A warning, never a problem: two buys of the same amount on the same day are
// legitimate, and refusing them would refuse a real operation.
func (s *AssistantService) markDuplicateTrades(
	ctx context.Context, userID, portfolioID string, proposals []domain.Proposal,
) {
	if s.ledger == nil || portfolioID == "" {
		// With no book settled there is nothing to compare against, and reading some
		// other book's ledger would answer a different question.
		return
	}
	wanted := false
	for i := range proposals {
		if proposals[i].Kind == domain.ProposalAddTrade && proposals[i].Trade != nil {
			wanted = true
			break
		}
	}
	if !wanted {
		return
	}

	existing, err := s.ledger.ListByPortfolio(ctx, userID, portfolioID)
	if err != nil {
		// The warning is a bonus; recording the trade is the point. A failed read
		// leaves it off rather than failing the turn.
		log.Printf("assistant: ledger for duplicate check %s/%s: %v", userID, portfolioID, err)
		return
	}
	seen := make(map[string]bool, len(existing))
	for _, trade := range existing {
		seen[domain.TradeIdentity(trade)] = true
	}
	for i := range proposals {
		if proposals[i].Kind != domain.ProposalAddTrade || proposals[i].Trade == nil {
			continue
		}
		row := *proposals[i].Trade
		key := domain.TradeIdentity(domain.Trade{
			Code: row.Code, Side: row.Side, TradeDate: row.TradeDate,
			Amount: row.Amount, Shares: row.Shares, Fee: row.Fee,
		})
		if seen[key] {
			proposals[i].Warnings = append(proposals[i].Warnings,
				"这本账里已经有一笔一模一样的记录（同一天、同一只、同金额同份额）。"+
					"如果这笔本来就是重复说的，确认会让流水多一条，落袋盈亏也会跟着变。")
			continue
		}
		// Marked as seen so a second identical row in this same turn is caught too:
		// one settlement row read twice is a real recognition failure.
		seen[key] = true
	}
}

// answerAccount answers a question about the account as a whole.
//
// No portfolio to resolve, which is the whole point: 「我一共交了多少手续费」 is not
// a question about a book, and sending it to the per-book path produced 「先告诉我
// 是哪个组合」 — a demand the question cannot satisfy.
func (s *AssistantService) answerAccount(
	ctx context.Context, userID, message string, history []AssistantTurnMessage, onDelta func(string),
) (AssistantTurnResult, error) {
	if s.askAccount == nil {
		return AssistantTurnResult{
			Reply:     "整个账户的合计问题这个版本还答不了，单个组合的可以问。",
			Proposals: []domain.Proposal{},
		}, nil
	}
	result, err := s.askWholeAccount(ctx, userID, AskCommand{
		Question: message, History: askTurnsFrom(history),
	}, onDelta)
	if err != nil {
		return AssistantTurnResult{}, err
	}
	reply := result.Answer
	if len(result.ContextNotes) > 0 {
		// Same channel the per-book answer uses: what this answer rests on.
		reply += "\n\n（" + strings.Join(result.ContextNotes, "；") + "）"
	}
	return AssistantTurnResult{Reply: reply, Proposals: []domain.Proposal{}}, nil
}

// assistantAskStreamer / assistantAskAccountStreamer are the optional streaming
// halves of AssistantAsk / AssistantAskAccount. Asserted rather than required,
// so a build wired with a non-streaming port keeps working.
type assistantAskStreamer interface {
	AskStream(ctx context.Context, userID string, cmd AskCommand, onDelta func(string)) (AskResult, error)
}

type assistantAskAccountStreamer interface {
	AskAccountStream(ctx context.Context, userID string, cmd AskCommand, onDelta func(string)) (AskResult, error)
}

func (s *AssistantService) askBook(ctx context.Context, userID string, cmd AskCommand,
	onDelta func(string)) (AskResult, error) {
	if streamer, ok := s.ask.(assistantAskStreamer); ok && onDelta != nil {
		return streamer.AskStream(ctx, userID, cmd, onDelta)
	}
	return s.ask.Ask(ctx, userID, cmd)
}

func (s *AssistantService) askWholeAccount(ctx context.Context, userID string, cmd AskCommand,
	onDelta func(string)) (AskResult, error) {
	if streamer, ok := s.askAccount.(assistantAskAccountStreamer); ok && onDelta != nil {
		return streamer.AskAccountStream(ctx, userID, cmd, onDelta)
	}
	return s.askAccount.AskAccount(ctx, userID, cmd)
}

// askTurnsFrom pairs the drawer's flat message list back into exchanges. A trailing
// unanswered message is dropped rather than paired with the next question.
func askTurnsFrom(history []AssistantTurnMessage) []AskTurn {
	turns := make([]AskTurn, 0, len(history)/2)
	for i := 0; i+1 < len(history); i += 2 {
		turns = append(turns, AskTurn{Question: history[i].Content, Answer: history[i+1].Content})
	}
	return turns
}

// whichPortfolioReply explains what is missing without pointing at a dead end.
//
// 「先打开那个组合」 alone was wrong for the commonest question this hits: 「今天适合
// 买什么」 is not a question about a portfolio at all, and opening one would produce
// 「这个我没有数据」 after a detour. So the reply names both the requirement and the
// feature that actually answers that.
func whichPortfolioReply(liveBooks int) string {
	if liveBooks == 0 {
		return "你还没有建过组合，我这边没有可看的东西。先在「组合」页建一个，再回来问。"
	}
	return "这个问题是按单个组合答的——看它的持仓、行情、穿透结果和最近判断。" +
		"所以先告诉我是哪个组合，或者打开那个组合再问。\n\n" +
		"要是想问整个账户的合计（一共赚了多少、手续费多少、哪本账赚最多），直接那样问就行，不用指定组合。\n\n" +
		"要是想问「买什么、怎么调」，那不是我这里能答好的：组合详情页的「调仓建议」才是干这个的。"
}

// book reads one book, or the zero value. A proposal validated against a zero book
// simply reports that the code is not held, which is the right answer when the book
// could not be read.
func (s *AssistantService) book(ctx context.Context, userID, portfolioID string) domain.Portfolio {
	if portfolioID == "" || s.portfolios == nil {
		return domain.Portfolio{}
	}
	books, err := s.portfolios.List(ctx, userID)
	if err != nil {
		return domain.Portfolio{}
	}
	for _, book := range books {
		if book.ID == portfolioID {
			return book
		}
	}
	return domain.Portfolio{}
}

// AssistantVisionPort reads a trade confirmation screenshot. Holdings screenshots
// go through the existing import task instead — see AssistantScreenshotQueue.
type AssistantVisionPort interface {
	TradesFromImage(ctx context.Context, req AssistantImageRequest, config domain.AIConfig) ([]domain.TradeProposal, error)
}

// AssistantImageRequest is one picture plus whatever was said with it.
type AssistantImageRequest struct {
	Image ImportImage
	// Note is the user's own words, which are the strongest hint available.
	Note string
	// Today comes from the server: a model left to guess the date resolves
	// 「今天」 to whenever it thinks it is.
	Today string
}

// AssistantTurnImageCommand is one message that came with a picture.
type AssistantTurnImageCommand struct {
	Message            string
	CurrentPortfolioID string
	// Intent, when set, is the user pressing 「这是交易记录」 — an explicit answer
	// that overrides the guess, so nothing needs routing.
	Intent  string
	History []AssistantTurnMessage
	Image   ImportImage
}

// TurnWithImage handles a turn that came with a picture.
//
// The router never sees the bytes: it is told there is an image and decides on the
// text alone, which keeps it a cheap text call. With no text there is nothing to
// route, so the picture is taken as a holdings screenshot — far more common than a
// settlement note — and the reply says so, with a switch on the client for the
// other reading. A wrong guess costs one recognition and writes nothing.
func (s *AssistantService) TurnWithImage(
	ctx context.Context, userID string, cmd AssistantTurnImageCommand,
) (AssistantTurnResult, error) {
	if err := ValidateImportImage(cmd.Image); err != nil {
		return AssistantTurnResult{}, err
	}
	message := strings.TrimSpace(cmd.Message)

	// The explicit switch. Nothing to route: the user has answered the question.
	if cmd.Intent == string(IntentAddTrade) {
		return s.tradesFromImage(ctx, userID, cmd, message)
	}

	// No text and no override: take it as a holdings screenshot. Deliberately before
	// the AI config read — parking a picture for the existing recognition task needs
	// no chat model at all.
	if message == "" {
		return s.queueScreenshot(userID, cmd.Image)
	}

	aiConfig, err := s.aiConfig(ctx, userID)
	if err != nil {
		return AssistantTurnResult{}, err
	}
	if s.router == nil {
		return AssistantTurnResult{}, fmt.Errorf("%w：本服务未启用 AI 助手", domain.ErrInvalidPortfolio)
	}
	route, err := s.router.Route(ctx, AssistantRouteRequest{
		Message:            message,
		CurrentPortfolioID: cmd.CurrentPortfolioID,
		Index:              s.buildIndex(ctx, userID),
		History:            s.trimHistory(cmd.History),
		HasImage:           true,
	}, aiConfig)
	if err != nil {
		return AssistantTurnResult{}, err
	}

	switch route.Intent {
	case IntentAddTrade:
		return s.tradesFromImage(ctx, userID, cmd, message)
	case IntentImportHoldings, IntentUnknown:
		return s.queueScreenshot(userID, cmd.Image)
	}

	// Any other intent is about the words, not the picture. Run the ordinary turn
	// and say the image went unused, rather than silently dropping it.
	result, err := s.Turn(ctx, userID, AssistantTurnCommand{
		Message:            message,
		CurrentPortfolioID: cmd.CurrentPortfolioID,
		History:            cmd.History,
	})
	if err != nil {
		return AssistantTurnResult{}, err
	}
	result.Reply = strings.TrimSpace(result.Reply + " 这张图我没用上——它看起来和这句话要做的事无关。")
	return result, nil
}

// queueScreenshot hands the picture to the recognition that already exists.
func (s *AssistantService) queueScreenshot(userID string, image ImportImage) (AssistantTurnResult, error) {
	if s.screenshots == nil {
		return AssistantTurnResult{}, errImportUnavailable
	}
	taskID, importID, err := s.screenshots.QueueScreenshot(userID, image)
	if err != nil {
		// A fake task id would leave the drawer waiting on a task that does not exist.
		return AssistantTurnResult{}, err
	}
	return AssistantTurnResult{
		// Says the assumption out loud, because it is a guess: the client offers
		// 「这是交易记录」 next to it.
		Reply:     "我理解成：持仓截图，正在识别，识别完把结果给你。",
		Proposals: []domain.Proposal{},
		TaskID:    taskID,
		ImportID:  importID,
	}, nil
}

// tradesFromImage reads a settlement screenshot into one proposal per row.
func (s *AssistantService) tradesFromImage(
	ctx context.Context, userID string, cmd AssistantTurnImageCommand, message string,
) (AssistantTurnResult, error) {
	if s.vision == nil {
		return AssistantTurnResult{
			Reply:     "这张图我读不出成交记录：当前没有可用的读图模型。可以按持仓截图导入，或者直接说一句「昨天买了 1000 块 110022」。",
			Proposals: []domain.Proposal{},
		}, nil
	}
	aiConfig, err := s.aiConfig(ctx, userID)
	if err != nil {
		return AssistantTurnResult{}, err
	}
	trades, err := s.vision.TradesFromImage(ctx, AssistantImageRequest{
		Image: cmd.Image,
		Note:  message,
		Today: s.today(),
	}, aiConfig)
	if err != nil {
		// 「读不出这张图」 and 「没听懂你说什么」 are different failures. Saying the
		// second sends the user off to rephrase a message that was fine.
		return AssistantTurnResult{
			Reply:     "这张图我读不出成交记录，换一张清楚点的，或者直接说一句也行。",
			Proposals: []domain.Proposal{},
		}, nil
	}
	if len(trades) == 0 {
		return AssistantTurnResult{
			Reply:     "这张图上我一笔成交都没认出来。要是持仓截图，直接发过来我按导入走。",
			Proposals: []domain.Proposal{},
		}, nil
	}

	// The drawer sends whichever book the user is looking at, and this path fills it
	// in rather than routing. An archived book filled in here produces a card that
	// cannot be confirmed and has no picker — a dead end — so it is left for the UI
	// to ask, and the reply says why.
	book := s.book(ctx, userID, cmd.CurrentPortfolioID)
	target, archived := cmd.CurrentPortfolioID, ""
	if book.Archived() {
		target, archived, book = "", book.Name, domain.Portfolio{}
	}

	proposals := make([]domain.Proposal, 0, len(trades))
	for i := range trades {
		trade := trades[i]
		proposal := domain.Proposal{
			Kind:        domain.ProposalAddTrade,
			PortfolioID: target,
			Trade:       &trade,
		}
		proposal.Summary = "我理解成：" + proposal.Kind.Label()
		proposal.Problems = domain.ValidateProposal(proposal, book, s.now())
		proposals = append(proposals, proposal)
	}
	// The same screenshot sent twice is the commonest way this path doubles a ledger.
	s.markDuplicateTrades(ctx, userID, target, proposals)
	reply := fmt.Sprintf("从这张图上读到 %d 笔，逐笔确认一下。", len(proposals))
	if archived != "" {
		reply += fmt.Sprintf("「%s」已归档、不接受新的写入，所以要选一本在用的组合。", archived)
	}
	return AssistantTurnResult{Reply: reply, Proposals: proposals}, nil
}
