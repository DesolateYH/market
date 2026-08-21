package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/alerteval"
	"market-backend/internal/infrastructure/repository"
)

// ErrAlertNotFound mirrors the repository not-found at the application layer.
var ErrAlertNotFound = errors.New("告警规则不存在或已被删除")

// ErrDuplicateAlertRule means another rule already watches exactly this.
//
// Not overridable, unlike the ledger's duplicate: a second identical rule has no
// use — it only sends the same notification twice.
var ErrDuplicateAlertRule = errors.New("这条告警和已有的一条一模一样")

type AlertRepo interface {
	CreateRule(ctx context.Context, userID string, r domain.AlertRule) (string, error)
	GetRule(ctx context.Context, userID, id string) (domain.AlertRule, error)
	ListRules(ctx context.Context, userID string) ([]domain.AlertRule, error)
	ListRulesByPortfolio(ctx context.Context, userID, portfolioID string) ([]domain.AlertRule, error)
	ListEnabledByPortfolio(ctx context.Context, userID, portfolioID string) ([]domain.AlertRule, error)
	UpdateRule(ctx context.Context, userID string, r domain.AlertRule) error
	MarkTriggered(ctx context.Context, userID, id string, firedAt int64) error
	DeleteRule(ctx context.Context, userID, id string) error
	CreateEvent(ctx context.Context, userID string, ev domain.AlertEvent) error
	ListEvents(ctx context.Context, userID, severity string, limit int) ([]domain.AlertEvent, error)
	ListEventsByPortfolio(ctx context.Context, userID, portfolioID string, limit int) ([]domain.AlertEvent, error)
}

// PriceSource reads recent observations from the market cache.
type PriceSource interface {
	RecentByCode(ctx context.Context, code string, limit int) ([]repository.CachedQuote, error)
}

// Dispatcher archives + fans out a notification (NotificationService satisfies it).
type Dispatcher interface {
	Dispatch(ctx context.Context, userID string, n domain.Notification, channels []string) (string, error)
}

// QuoteFetcher fetches a live quote (marketdata.Provider satisfies it).
type QuoteFetcher interface {
	Quote(ctx context.Context, code string, tushareToken string) (domain.AssetQuote, error)
}

// MarketCacheWriter persists a fetched quote (MarketCacheRepository satisfies it).
type MarketCacheWriter interface {
	Put(ctx context.Context, quote domain.AssetQuote, observedAt int64) error
}

// PerformancePort computes portfolio drawdown for drawdown-metric alerts (optional).
type PerformancePort interface {
	// CurrentDrawdownPct, not the max: see PerformanceService.CurrentDrawdownPct.
	CurrentDrawdownPct(ctx context.Context, userID, portfolioID string) (float64, error)
}

type AlertServiceArgs struct {
	Alerts        AlertRepo
	Prices        PriceSource
	Notifications Dispatcher
	Portfolios    PortfolioRepo
	// Optional: only needed for the standalone evaluate_alerts (live refresh) path.
	Quotes      QuoteFetcher
	CacheWriter MarketCacheWriter
	Config      ConfigSource
	// Optional: enables portfolio_drawdown_pct metric evaluation.
	Performance PerformancePort
	// Optional: enables industry_top_weight_pct metric evaluation.
	Industry AlertIndustryPort
}

// AlertIndustryPort classifies where a book's money sits by industry
// (application.IndustryMixService).
type AlertIndustryPort interface {
	IndustryMix(ctx context.Context, userID, portfolioID string) (domain.IndustryMix, error)
}

type AlertService struct {
	// now is injectable so a rule's age is testable without waiting.
	now           func() time.Time
	alerts        AlertRepo
	prices        PriceSource
	notifications Dispatcher
	portfolios    PortfolioRepo
	quotes        QuoteFetcher
	cacheWriter   MarketCacheWriter
	config        ConfigSource
	performance   PerformancePort
	industry      AlertIndustryPort
	allPortfolios OwnedPortfolioLister
	batchQuotes   BatchQuoteResolver
}

// WithAllPortfolios enables the periodic sweep across every account. Without it
// EvaluateAll is a no-op.
func (s *AlertService) WithAllPortfolios(all OwnedPortfolioLister) *AlertService {
	s.allPortfolios = all
	return s
}

// WithQuoteRefresher gives the sweep a batched way to freshen the market cache
// before evaluating, so N holdings cost one round trip instead of N.
func (s *AlertService) WithQuoteRefresher(q BatchQuoteResolver) *AlertService {
	s.batchQuotes = q
	return s
}

// EvaluateAll evaluates every account's enabled rules and returns how many
// portfolios it looked at.
//
// Until this existed, rules were only evaluated by an analysis run or by a
// separate evaluate_alerts schedule the user also had to create — so somebody who
// set up a stop-loss and nothing else was never alerted, and the rule sat there
// enabled and silent. Cooldown and quiet hours already bound how often a firing
// rule can reach anyone, so running on a timer does not make alerts noisier.
func (s *AlertService) EvaluateAll(ctx context.Context) (int, error) {
	if s.allPortfolios == nil {
		return 0, nil
	}
	owned, err := s.allPortfolios.ListAllOwned(ctx)
	if err != nil {
		return 0, fmt.Errorf("alert sweep: list portfolios: %w", err)
	}
	evaluated := 0
	for _, item := range owned {
		if err := ctx.Err(); err != nil {
			return evaluated, err
		}
		rules, err := s.alerts.ListEnabledByPortfolio(ctx, item.UserID, item.Portfolio.ID)
		if err != nil {
			log.Printf("alert sweep: rules for %s: %v", item.Portfolio.ID, err)
			continue
		}
		// No rules means nothing to check, and no reason to spend an upstream
		// quote fetch on it.
		if len(rules) == 0 {
			continue
		}
		s.refreshQuotes(ctx, item)
		if _, err := s.EvaluatePortfolio(ctx, item.UserID, item.Portfolio.ID); err != nil {
			// Best-effort per portfolio: one unreadable book must not stop the rest.
			log.Printf("alert sweep: evaluate %s: %v", item.Portfolio.ID, err)
		}
		evaluated++
	}
	return evaluated, nil
}

// refreshQuotes tops up the market cache for one portfolio. The resolver writes
// what it fetches to the same cache the evaluation reads, so this only has to ask.
func (s *AlertService) refreshQuotes(ctx context.Context, item repository.OwnedPortfolio) {
	if s.batchQuotes == nil || len(item.Portfolio.Holdings) == 0 {
		return
	}
	codes := make([]string, 0, len(item.Portfolio.Holdings))
	for _, h := range item.Portfolio.Holdings {
		codes = append(codes, h.Code)
	}
	s.batchQuotes.Quotes(ctx, item.UserID, codes)
}

func NewAlertService(args AlertServiceArgs) *AlertService {
	return &AlertService{
		now:    time.Now,
		alerts: args.Alerts, prices: args.Prices, notifications: args.Notifications,
		portfolios: args.Portfolios, quotes: args.Quotes, cacheWriter: args.CacheWriter,
		config: args.Config, performance: args.Performance, industry: args.Industry,
	}
}

func defaultChannels(ch []string) []string {
	if len(ch) == 0 {
		return []string{"inapp"}
	}
	return ch
}

// outboundChannels is where a firing rule may deliver right now. Inside a quiet
// window nothing goes out — the notification is still archived in-app by
// Dispatch, so the alert is waiting on the page rather than lost.
func outboundChannels(rule domain.AlertRule, now time.Time) []string {
	channels := defaultChannels(rule.Channels)
	if rule.InQuietHours(now) {
		return nil
	}
	return channels
}

func defaultSeverity(s domain.AlertSeverity) domain.AlertSeverity {
	if s == "" {
		return domain.SeverityWarning
	}
	return s
}

func (s *AlertService) CreateRule(ctx context.Context, userID string, rule domain.AlertRule) (string, error) {
	if err := domain.ValidateAlertRule(rule); err != nil {
		return "", err
	}
	if err := s.refuseDuplicateRule(ctx, userID, rule); err != nil {
		return "", err
	}
	rule.Channels = defaultChannels(rule.Channels)
	rule.Severity = defaultSeverity(rule.Severity)
	if rule.CooldownMinutes <= 0 {
		rule.CooldownMinutes = 60
	}
	return s.alerts.CreateRule(ctx, userID, rule)
}

// refuseDuplicateRule stops a second rule watching exactly what an existing one
// watches, at the same threshold.
//
// A hard refusal, unlike the ledger's duplicate question. Two buys of the same
// amount on the same day are a real thing that happens; two identical alert rules
// are not — they can only produce two notifications for one event, two rows in the
// event history, and a 「近 30 天触发 N 次」 on each card that reports half the
// truth. Wanting a second channel or a different wording is an edit to the rule
// that already exists.
//
// The existing rule is named, because 「已经有一条了」 without saying which leaves
// the user hunting through a list for something they cannot identify.
//
// A failed read lets the write through: this guard is worth refusing a duplicate,
// not worth blocking someone from creating an alert because a list query failed.
func (s *AlertService) refuseDuplicateRule(ctx context.Context, userID string, rule domain.AlertRule) error {
	existing, err := s.alerts.ListRules(ctx, userID)
	if err != nil {
		return nil
	}
	identity := domain.AlertRuleIdentity(rule)
	for _, other := range existing {
		if other.ID != rule.ID && domain.AlertRuleIdentity(other) == identity {
			return fmt.Errorf("%w：已经有一条「%s」在盯同一件事（同一组合、同一标的、同一指标、同一阈值），改那条就行",
				ErrDuplicateAlertRule, other.Name)
		}
	}
	return nil
}

func (s *AlertService) GetRule(ctx context.Context, userID, id string) (domain.AlertRule, error) {
	return s.alerts.GetRule(ctx, userID, id)
}

// ListRules answers the account's rules, marking the ones that cannot fire.
//
// Archiving a book drops it out of the sweep — that is the point of archiving —
// but the rule went on reading 启用 while it had silently stopped working. An
// alert someone is relying on that has quietly died is worse than one that was
// never created.
func (s *AlertService) ListRules(ctx context.Context, userID, portfolioID string) ([]domain.AlertRule, error) {
	var rules []domain.AlertRule
	var err error
	if portfolioID != "" {
		rules, err = s.alerts.ListRulesByPortfolio(ctx, userID, portfolioID)
	} else {
		rules, err = s.alerts.ListRules(ctx, userID)
	}
	if err != nil {
		return nil, err
	}
	return s.markFiredWindows(s.markFiredCounts(ctx, userID, s.markArchivedBooks(ctx, userID, rules))), nil
}

// AlertFiredWindowDays is the window RecentFiredCount covers.
//
// A month: long enough that a rule which fires on a normal market move has done so
// at least once, short enough that "41 times" reads as noise rather than as a year
// of ordinary work. The number is stated in the UI beside the count.
const AlertFiredWindowDays = 30

// AlertEventCounter counts recent firings per rule in one grouped query
// (repository.AlertRepository). Optional: a service without it lists rules with the
// count marked unknown rather than reporting a zero it did not measure.
type AlertEventCounter interface {
	CountEventsByRuleSince(ctx context.Context, userID string, days int) (map[string]int, error)
}

// markFiredCounts fills in how often each rule has fired lately.
//
// The counts are context on a page whose job is to list the rules, so a failed
// count leaves them on screen with the number marked unknown. Reporting 0 instead
// would say "this rule has never gone off", which is the opposite of "nobody knows".
func (s *AlertService) markFiredCounts(ctx context.Context, userID string, rules []domain.AlertRule) []domain.AlertRule {
	counter, ok := s.alerts.(AlertEventCounter)
	if !ok {
		for i := range rules {
			rules[i].FiredCountUnknown = true
		}
		return rules
	}
	counts, err := counter.CountEventsByRuleSince(ctx, userID, AlertFiredWindowDays)
	if err != nil {
		log.Printf("alert rules: firing counts for %s: %v", userID, err)
		for i := range rules {
			rules[i].FiredCountUnknown = true
		}
		return rules
	}
	for i := range rules {
		rules[i].RecentFiredCount = counts[rules[i].ID]
	}
	return rules
}

// WithClock replaces the clock a rule's age is measured against.
func (s *AlertService) WithClock(now func() time.Time) *AlertService {
	if now != nil {
		s.now = now
	}
	return s
}

// markFiredWindows records the window each count actually covers.
//
// A rule younger than the standard window gets its own age: it could not have fired
// before it existed, so the shorter window is the truthful denominator and the UI
// stops asking why a two-day-old rule has been quiet for a month.
func (s *AlertService) markFiredWindows(rules []domain.AlertRule) []domain.AlertRule {
	now := s.now()
	for i := range rules {
		window := AlertFiredWindowDays
		if !rules[i].CreatedAt.IsZero() {
			// A rule with no creation time keeps the full window: guessing an age
			// would put a fabricated denominator in front of the reader.
			if age := int(now.Sub(rules[i].CreatedAt).Hours() / 24); age < window {
				if age < 0 {
					// Clock skew between writer and reader is not a negative age.
					age = 0
				}
				window = age
			}
		}
		rules[i].FiredWindowDays = window
	}
	return rules
}

// markArchivedBooks looks each rule's book up once per distinct id.
//
// A portfolio that cannot be read is left unmarked rather than assumed archived:
// telling someone their alerts are dead when they are fine is the worse error,
// and it is the one a transient read failure would produce on every rule at once.
func (s *AlertService) markArchivedBooks(ctx context.Context, userID string, rules []domain.AlertRule) []domain.AlertRule {
	archived := map[string]bool{}
	for i, rule := range rules {
		state, known := archived[rule.PortfolioID]
		if !known {
			portfolio, err := s.portfolios.Get(ctx, userID, rule.PortfolioID)
			if err != nil {
				continue
			}
			state = portfolio.Archived()
			archived[rule.PortfolioID] = state
		}
		rules[i].PortfolioArchived = state
	}
	return rules
}

func (s *AlertService) UpdateRule(ctx context.Context, userID, id string, rule domain.AlertRule) error {
	rule.ID = id
	if err := domain.ValidateAlertRule(rule); err != nil {
		return err
	}
	// Editing a rule into a copy of another doubles the notifications just as
	// surely as creating it twice would. Its own id is excluded, so saving an
	// otherwise-unchanged rule works.
	if err := s.refuseDuplicateRule(ctx, userID, rule); err != nil {
		return err
	}
	rule.Channels = defaultChannels(rule.Channels)
	rule.Severity = defaultSeverity(rule.Severity)
	if rule.CooldownMinutes <= 0 {
		rule.CooldownMinutes = 60
	}
	return s.alerts.UpdateRule(ctx, userID, rule)
}

func (s *AlertService) DeleteRule(ctx context.Context, userID, id string) error {
	return s.alerts.DeleteRule(ctx, userID, id)
}

// AlertEventFilter narrows the fired-event history. The zero value is "everything".
//
// A struct rather than a run of string parameters: three of them are ids and
// severities that all look alike at a call site, and mis-ordering two would filter
// by the wrong thing without ever failing to compile.
type AlertEventFilter struct {
	PortfolioID string
	// RuleID is the narrowest filter and wins over PortfolioID, which it implies:
	// a rule belongs to exactly one book.
	RuleID   string
	Severity string
}

// ListEvents is the fired-event history behind the filter, newest first.
//
// Each repository query carries the clauses its index supports and the rest is
// applied to the (already limit-capped) page in memory. That is a deliberate
// trade: a page short of `limit` after in-memory filtering just means the caller
// asks for a bigger slice, which is what 加载更多 already does.
func (s *AlertService) ListEvents(ctx context.Context, userID string, f AlertEventFilter, limit int) ([]domain.AlertEvent, error) {
	var events []domain.AlertEvent
	var err error
	switch {
	case f.RuleID != "":
		byRule, ok := s.alerts.(AlertEventsByRule)
		if !ok {
			// Without the query there is no honest answer: returning the book's whole
			// history under a per-rule heading would be worse than saying no.
			return nil, fmt.Errorf("按规则筛选触发记录暂不可用")
		}
		events, err = byRule.ListEventsByRule(ctx, userID, f.RuleID, limit)
	case f.PortfolioID != "":
		events, err = s.alerts.ListEventsByPortfolio(ctx, userID, f.PortfolioID, limit)
	default:
		// The account-wide query is the only one with a severity clause of its own.
		return s.alerts.ListEvents(ctx, userID, f.Severity, limit)
	}
	if err != nil || f.Severity == "" {
		return events, err
	}
	filtered := make([]domain.AlertEvent, 0, len(events))
	for _, ev := range events {
		if string(ev.Severity) == f.Severity {
			filtered = append(filtered, ev)
		}
	}
	return filtered, nil
}

// AlertEventsByRule reads one rule's firing history
// (repository.AlertRepository). Optional, like the counter: a service wired
// without it refuses the filter rather than widening it silently.
type AlertEventsByRule interface {
	ListEventsByRule(ctx context.Context, userID, ruleID string, limit int) ([]domain.AlertEvent, error)
}

// TestResult is the dry-run outcome for the UI "试跑" button.
type TestResult struct {
	WouldTrigger  bool    `json:"would_trigger"`
	ObservedValue float64 `json:"observed_value"`
	Message       string  `json:"message"`
}

func (s *AlertService) TestRule(ctx context.Context, userID, id string) (TestResult, error) {
	rule, err := s.alerts.GetRule(ctx, userID, id)
	if err != nil {
		return TestResult{}, err
	}
	res, err := s.evaluateRule(ctx, userID, rule)
	if err != nil {
		return TestResult{}, err
	}
	return TestResult{WouldTrigger: res.Triggered, ObservedValue: res.Observed, Message: res.Message}, nil
}

// EvaluationSummary is what an evaluation run did, so a scheduled job can log
// something more useful than "done".
type EvaluationSummary struct {
	Fetched      int // quotes refreshed
	FailedQuotes int // codes the upstream could not price
	Evaluated    int // enabled rules considered
	Triggered    int // rules that fired (cooldown excluded)
	Suppressed   int // rules that would have fired but are cooling down
	Errored      int // rules whose evaluation failed (indistinguishable from "did not fire" until now)
}

func (s EvaluationSummary) String() string {
	text := fmt.Sprintf("评估 %d 条规则，触发 %d 条", s.Evaluated, s.Triggered)
	if s.Suppressed > 0 {
		text += fmt.Sprintf("，冷却中 %d 条", s.Suppressed)
	}
	if s.Errored > 0 {
		text += fmt.Sprintf("，%d 条评估失败", s.Errored)
	}
	if s.Fetched > 0 || s.FailedQuotes > 0 {
		text += fmt.Sprintf("（刷新行情 %d 个", s.Fetched)
		if s.FailedQuotes > 0 {
			text += fmt.Sprintf("，%d 个取价失败", s.FailedQuotes)
		}
		text += "）"
	}
	return text
}

// EvaluatePortfolio evaluates all enabled rules for a portfolio against cached
// prices, firing (with cooldown) any that trigger. Best-effort per rule.
func (s *AlertService) EvaluatePortfolio(ctx context.Context, userID, portfolioID string) (EvaluationSummary, error) {
	summary := EvaluationSummary{}
	rules, err := s.alerts.ListEnabledByPortfolio(ctx, userID, portfolioID)
	if err != nil {
		return summary, fmt.Errorf("alert eval: list rules: %w", err)
	}
	summary.Evaluated = len(rules)
	now := time.Now()
	for _, rule := range rules {
		res, err := s.evaluateRule(ctx, userID, rule)
		if err != nil {
			// Still best-effort — one unreadable price must not stop the other
			// rules — but the run has to admit it happened.
			summary.Errored++
			log.Printf("alert eval: rule %s (%s): %v", rule.ID, rule.Name, err)
			continue
		}
		if !res.Triggered {
			continue
		}
		if inCooldown(rule, now) {
			summary.Suppressed++
			continue
		}
		s.fire(ctx, userID, rule, res, now)
		summary.Triggered++
	}
	return summary, nil
}

// RefreshAndEvaluate fetches fresh quotes for the portfolio's holdings, writes
// them to the cache, then evaluates. Used by the standalone evaluate_alerts job.
func (s *AlertService) RefreshAndEvaluate(ctx context.Context, userID, portfolioID string) (EvaluationSummary, error) {
	if s.quotes == nil || s.cacheWriter == nil {
		return EvaluationSummary{}, fmt.Errorf("alert refresh: quote fetcher/cache not configured")
	}
	portfolio, err := s.portfolios.Get(ctx, userID, portfolioID)
	if err != nil {
		return EvaluationSummary{}, err
	}
	var tushareToken string
	if s.config != nil {
		if ai, err := s.config.GetAIConfig(ctx, userID); err == nil {
			tushareToken = ai.TushareToken
		}
	}
	observedAt := time.Now().Unix()
	fetched, failed := 0, 0
	for _, h := range portfolio.Holdings {
		quote, err := s.quotes.Quote(ctx, h.Code, tushareToken)
		if err != nil || quote.Code == "" {
			failed++ // best-effort; skip codes we couldn't fetch
			continue
		}
		_ = s.cacheWriter.Put(ctx, quote, observedAt)
		fetched++
	}
	summary, err := s.EvaluatePortfolio(ctx, userID, portfolioID)
	summary.Fetched, summary.FailedQuotes = fetched, failed
	return summary, err
}

func (s *AlertService) evaluateRule(ctx context.Context, userID string, rule domain.AlertRule) (alerteval.Result, error) {
	if rule.Metric == domain.MetricPortfolioDrawdownPct {
		if s.performance == nil {
			return alerteval.Result{Message: "回撤评估未启用"}, nil
		}
		dd, err := s.performance.CurrentDrawdownPct(ctx, userID, rule.PortfolioID)
		if err != nil {
			return alerteval.Result{}, fmt.Errorf("alert eval: drawdown for %s: %w", rule.PortfolioID, err)
		}
		triggered := rule.Comparator.Compare(dd, rule.Threshold)
		return alerteval.Result{
			Triggered: triggered,
			Observed:  dd,
			Message:   fmt.Sprintf("组合最大回撤 %.2f%% %s 阈值 %.2f%%", dd, comparatorWordForRule(rule.Comparator), rule.Threshold),
		}, nil
	}

	if rule.Metric == domain.MetricIndustryTopWeightPct {
		return s.evaluateIndustryConcentration(ctx, userID, rule)
	}

	holdings, codes, err := s.codesFor(ctx, userID, rule)
	if err != nil {
		return alerteval.Result{}, fmt.Errorf("alert eval: codes for rule %s: %w", rule.ID, err)
	}
	label := ""
	for _, h := range holdings {
		if h.Code == rule.Code {
			label = strings.TrimSpace(h.Name)
			break
		}
	}
	recent := make(map[string][]float64, len(codes))
	reported := make(map[string]float64, len(codes))
	now := time.Now()
	for _, code := range codes {
		cached, err := s.prices.RecentByCode(ctx, code, 2)
		if err != nil {
			return alerteval.Result{}, fmt.Errorf("alert eval: prices for %s: %w", code, err)
		}
		series := make([]float64, 0, len(cached))
		for _, c := range cached {
			series = append(series, c.Price)
		}
		recent[code] = series
		// The newest cached row still carries the quote the source returned, so
		// a 涨跌幅 rule can use today's real move instead of the difference
		// between two cache rows written minutes apart.
		if len(cached) > 0 {
			if pct, ok := cached[0].Quote.TodayChangePct(now); ok {
				reported[code] = pct
			}
		}
	}
	return alerteval.Evaluate(alerteval.Inputs{Rule: rule, Holdings: holdings, Recent: recent, Reported: reported, Label: label}), nil
}

func comparatorWordForRule(c domain.Comparator) string {
	if c == domain.ComparatorLT {
		return "低于"
	}
	return "高于"
}

// codesFor returns the holdings (for weighting and for naming the rule's code
// in messages) and the set of codes a rule needs.
func (s *AlertService) codesFor(ctx context.Context, userID string, rule domain.AlertRule) ([]domain.Holding, []string, error) {
	portfolio, err := s.portfolios.Get(ctx, userID, rule.PortfolioID)
	if err != nil {
		return nil, nil, err
	}
	if rule.Metric.RequiresCode() {
		return portfolio.Holdings, []string{rule.Code}, nil
	}
	codes := make([]string, 0, len(portfolio.Holdings))
	for _, h := range portfolio.Holdings {
		codes = append(codes, h.Code)
	}
	return portfolio.Holdings, codes, nil
}

func inCooldown(rule domain.AlertRule, now time.Time) bool {
	if rule.LastTriggeredAt == nil || rule.CooldownMinutes <= 0 {
		return false
	}
	return now.Sub(*rule.LastTriggeredAt) < time.Duration(rule.CooldownMinutes)*time.Minute
}

func (s *AlertService) fire(ctx context.Context, userID string, rule domain.AlertRule, res alerteval.Result, now time.Time) {
	// Persist the cooldown FIRST. If this write fails, skip firing this cycle
	// rather than risk a duplicate-notification storm on the next evaluation.
	if err := s.alerts.MarkTriggered(ctx, userID, rule.ID, now.Unix()); err != nil {
		return
	}
	severity := defaultSeverity(rule.Severity)
	_ = s.alerts.CreateEvent(ctx, userID, domain.AlertEvent{
		// The name goes in with the event: the rule may be deleted or renamed
		// later, and the history has to stay readable either way.
		RuleID: rule.ID, RuleName: rule.Name, PortfolioID: rule.PortfolioID, Severity: severity,
		Message: res.Message, ObservedValue: res.Observed, Threshold: rule.Threshold,
	})
	payload, _ := json.Marshal(map[string]string{"rule_id": rule.ID, "portfolio_id": rule.PortfolioID})
	body := res.Message
	if rule.InQuietHours(now) {
		body += fmt.Sprintf("（%s-%s 免打扰时段内触发，仅站内记录）", rule.QuietFrom, rule.QuietTo)
	}
	_, _ = s.notifications.Dispatch(ctx, userID, domain.Notification{
		Kind: domain.NotificationKindAlert, Severity: severity,
		Title: fmt.Sprintf("告警：%s", rule.Name), BodyMD: body, Payload: payload,
	}, outboundChannels(rule, now))
}

// evaluateIndustryConcentration watches the largest industry's share of the book,
// which needs a look-through and a classification and so cannot live in the pure
// engine — the same reason drawdown is evaluated here.
//
// Coverage below domain.XRayLowIndustryCoveragePct produces an explained
// non-trigger rather than a comparison. Weights are over the whole holdings total,
// so an unreachable classifier files everything as unclassified and the largest
// slice reads 0%: a "warn above 25%" rule would go permanently quiet, and this is
// a rule people set precisely so they do not have to keep checking.
func (s *AlertService) evaluateIndustryConcentration(ctx context.Context, userID string, rule domain.AlertRule) (alerteval.Result, error) {
	if s.industry == nil {
		return alerteval.Result{Message: "行业集中度评估未启用"}, nil
	}
	mix, err := s.industry.IndustryMix(ctx, userID, rule.PortfolioID)
	if err != nil {
		return alerteval.Result{}, fmt.Errorf("alert eval: industry mix for %s: %w", rule.PortfolioID, err)
	}
	top, ok := domain.TopIndustry(mix)
	if !ok {
		coverage := 0.0
		if mix.TotalAmount > 0 {
			coverage = mix.ClassifiedAmount / mix.TotalAmount * 100
		}
		return alerteval.Result{Message: fmt.Sprintf(
			"只有 %.0f%% 的持仓能归到行业（低于 %.0f%%），这次不判断行业集中度——占比的分母是全部持仓，归类不足时最大行业会显得很小",
			coverage, domain.XRayLowIndustryCoveragePct)}, nil
	}
	return alerteval.Result{
		Triggered: rule.Comparator.Compare(top.WeightPct, rule.Threshold),
		Observed:  top.WeightPct,
		Message: fmt.Sprintf("最大行业 %s 占 %.2f%% %s 阈值 %.2f%%（分母是全部持仓，已归类 %.0f%%）",
			top.Industry, top.WeightPct, comparatorWordForRule(rule.Comparator), rule.Threshold,
			mix.ClassifiedAmount/mix.TotalAmount*100),
	}, nil
}
