package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

// AssistantExtractors holds the four narrow extractors.
//
// One per intent, each with its own prompt saying one thing. This app's extraction
// accuracy comes from prompts that stay narrow; a single prompt carrying five
// schemas would trade that away for one fewer call.
type AssistantExtractors struct {
	generator TextGenerator
}

func NewAssistantExtractors() AssistantExtractors {
	return NewAssistantExtractorsWithGenerator(NewAnalyzerDispatcher())
}

func NewAssistantExtractorsWithGenerator(generator TextGenerator) AssistantExtractors {
	return AssistantExtractors{generator: generator}
}

const assistantExtractSystemPrompt = `你是一个严格的信息抽取器。只输出 JSON 对象，不输出 Markdown、解释或代码块。
只使用用户明确给出的信息，不得推断、补全或编造任何数值、代码或日期。用户没说的字段一律省略。`

// extractInto runs one extraction and decodes it. Every extractor shares this, so
// a provider that wraps JSON in a code fence is handled in one place.
func (s AssistantExtractors) extractInto(
	ctx context.Context, prompt string, config domain.AIConfig, into any, what string,
) error {
	text, err := s.generator.GenerateText(ctx, assistantExtractSystemPrompt, prompt, config)
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(extractJSONPayload(text)), into); err != nil {
		return fmt.Errorf("parse assistant %s JSON: %w", what, err)
	}
	return nil
}

// promptHeader is the part every extractor repeats: today's date and the message.
func promptHeader(req application.AssistantExtractRequest) string {
	var b strings.Builder
	fmt.Fprintf(&b, "今天是 %s（交易所时区）。相对日期（昨天、上周五）以此为准，不要自己推测今天几号。\n\n", req.Today)
	for _, turn := range req.History {
		fmt.Fprintf(&b, "%s：%s\n", turn.Role, turn.Content)
	}
	fmt.Fprintf(&b, "\n用户这句话：\n%s\n", req.Message)
	return b.String()
}

// tradeReply mirrors domain.TradeProposal, with shares as a pointer so an absent
// share count stays absent. The ledger treats a missing count as unknown, not as
// zero shares, and that distinction is load-bearing for cost amortization.
type tradeReply struct {
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Side      string   `json:"side"`
	TradeDate string   `json:"trade_date"`
	Amount    float64  `json:"amount"`
	Shares    *float64 `json:"shares"`
	Fee       float64  `json:"fee"`
	Note      string   `json:"note"`
}

// MaxAssistantTradesPerTurn bounds how many rows one sentence can produce.
//
// A sentence naming more trades than this is a pasted statement, and that has its
// own path — the settlement screenshot. The cap is in the prompt as well as here so
// the model stops rather than being truncated silently.
const MaxAssistantTradesPerTurn = 20

// tradesReply is the wrapper the model answers in. A list because one sentence
// routinely carries two rows (「昨天买了 1000 块 110022，前天卖了 500 块 005827」),
// and the single-object shape dropped everything after the first without saying so.
type tradesReply struct {
	Trades []tradeReply `json:"trades"`
	// tradeReply is embedded flat as well, so a model that ignores the wrapper and
	// answers with a bare trade object is still understood rather than wasting the
	// turn. Only read when Trades is empty.
	tradeReply
}

// Trade reads every ledger row in one message.
func (s AssistantExtractors) Trade(
	ctx context.Context, req application.AssistantExtractRequest, config domain.AIConfig,
) ([]domain.TradeProposal, error) {
	prompt := fmt.Sprintf(`从用户这句话里抽出交易流水。**一句话里可能有好几笔，每一笔都要抽出来。**

输出格式：{"trades": [{"code": "", "name": "", "side": "", "trade_date": "YYYY-MM-DD", "amount": 0, "shares": 0, "fee": 0, "note": ""}]}

字段要求：
1. side 只能是 buy（买入）、sell（卖出）、dividend（分红）三者之一；
2. amount 是这笔交易的金额，必须大于 0。买还是卖由 side 决定，不要用负数表示卖出；
3. **shares（份额）用户没说就整个省略这个字段**，不要填 0——流水里「没记份额」和「份额是 0」是两件不同的事；
4. fee 用户没说就省略；
5. trade_date 用 YYYY-MM-DD。用户说「昨天」就按上面给的今天往前推一天；完全没提日期就填今天；
6. code 用用户给的代码原文；用户只说了名字（如「茅台」）就把名字填进 name、code 留空；
7. **一笔就给一个元素，不要把两笔合成一笔、也不要把一笔拆成两笔**；最多 %d 笔，更多的请用交易记录截图；
8. 这句话里一笔都没有就返回 {"trades": []}，不要编一笔出来。

`, MaxAssistantTradesPerTurn) + promptHeader(req)

	var reply tradesReply
	if err := s.extractInto(ctx, prompt, config, &reply, "trade"); err != nil {
		return nil, err
	}
	rows := reply.Trades
	if len(rows) == 0 && strings.TrimSpace(reply.Side) != "" {
		rows = []tradeReply{reply.tradeReply}
	}
	if len(rows) > MaxAssistantTradesPerTurn {
		rows = rows[:MaxAssistantTradesPerTurn]
	}
	trades := make([]domain.TradeProposal, 0, len(rows))
	for _, row := range rows {
		trades = append(trades, domain.TradeProposal{
			Code: strings.TrimSpace(row.Code), Name: strings.TrimSpace(row.Name),
			Side: domain.TradeSide(strings.TrimSpace(row.Side)), TradeDate: strings.TrimSpace(row.TradeDate),
			Amount: row.Amount, Shares: row.Shares, Fee: row.Fee, Note: strings.TrimSpace(row.Note),
		})
	}
	return trades, nil
}

type holdingPatchReply struct {
	Code       string   `json:"code"`
	Add        bool     `json:"add"`
	Remove     bool     `json:"remove"`
	Amount     *float64 `json:"amount"`
	CostAmount *float64 `json:"cost_amount"`
	Name       string   `json:"name"`
}

type holdingsReply struct {
	Patches    []holdingPatchReply `json:"patches"`
	CashAmount *float64            `json:"cash_amount"`
}

// Holdings reads a set of row changes against the book as it stands.
func (s AssistantExtractors) Holdings(
	ctx context.Context, req application.AssistantExtractRequest, config domain.AIConfig,
) (domain.HoldingsProposal, error) {
	var rows strings.Builder
	for _, h := range req.Book.Holdings {
		fmt.Fprintf(&rows, "- %s %s：金额 %.2f，成本 %.2f\n", h.Code, h.Name, h.Amount, h.CostAmount)
	}
	prompt := `从用户这句话里抽出对持仓的改动。

输出格式：{"patches": [{"code": "", "add": false, "remove": false, "amount": 0, "cost_amount": 0, "name": ""}], "cash_amount": 0}

字段要求：
1. **改已有的行**：code 必须是下面「这个组合现有的持仓」里列出的代码，add 留 false；
2. **加一行新的**：用户说「加进来 / 新增 / 买了一只之前没有的」时 add 填 true，
   此时 code 是这个组合里**没有**的代码、amount 必填，name 是用户说的名字（没说就省略）；
   已经在持仓里的代码**不要**用 add——那会让同一个代码占两行；
3. **用户没提到的字段整个省略**——省略表示「别动它」，填 0 表示「改成 0」，两者完全不同；
4. remove 为 true 表示删掉这一行，此时不要同时给 amount 或 cost_amount；
5. 同一个代码只能出现一条改动；
6. cash_amount 只在用户明确说了现金时才给；
7. 用户这句话没有要求改任何东西，就返回 {"patches": []}。

这个组合现有的持仓：
` + rows.String() + fmt.Sprintf("现金：%.2f\n\n", req.Book.CashAmount) + promptHeader(req)

	var reply holdingsReply
	if err := s.extractInto(ctx, prompt, config, &reply, "holdings"); err != nil {
		return domain.HoldingsProposal{}, err
	}
	out := domain.HoldingsProposal{Patches: []domain.HoldingPatch{}, CashAmount: reply.CashAmount}
	for _, patch := range reply.Patches {
		out.Patches = append(out.Patches, domain.HoldingPatch{
			Code: strings.TrimSpace(patch.Code), Add: patch.Add, Remove: patch.Remove,
			Amount: patch.Amount, CostAmount: patch.CostAmount, Name: strings.TrimSpace(patch.Name),
		})
	}
	return out, nil
}

type watchlistReply struct {
	Name  string `json:"name"`
	Items []struct {
		Code string `json:"code"`
		Note string `json:"note"`
	} `json:"items"`
}

// Watchlist reads which codes to watch and where.
func (s AssistantExtractors) Watchlist(
	ctx context.Context, req application.AssistantExtractRequest, config domain.AIConfig,
) (domain.WatchlistProposal, error) {
	prompt := `从用户这句话里抽出要加入观察名单的标的。

输出格式：{"name": "", "items": [{"code": "", "note": ""}]}

字段要求：
1. name 是目标名单的名字。用户点了名就用那个名字；没点名就用「观察名单」；
2. items 里每个 code 用用户给的代码原文；用户只说了名字就把名字填进 code（后端会去解析）；
3. note 是用户给这个标的写的备注，没有就省略。

已有的名单：` + strings.Join(req.Index.Watchlists, "、") + `

` + promptHeader(req)

	var reply watchlistReply
	if err := s.extractInto(ctx, prompt, config, &reply, "watchlist"); err != nil {
		return domain.WatchlistProposal{}, err
	}
	out := domain.WatchlistProposal{Name: strings.TrimSpace(reply.Name), Items: []domain.WatchlistItem{}}
	if out.Name == "" {
		out.Name = "观察名单"
	}
	for _, item := range reply.Items {
		out.Items = append(out.Items, domain.WatchlistItem{
			Code: strings.TrimSpace(item.Code), Note: strings.TrimSpace(item.Note),
		})
	}
	return out, nil
}

type alertReply struct {
	Name       string  `json:"name"`
	Metric     string  `json:"metric"`
	Comparator string  `json:"comparator"`
	Threshold  float64 `json:"threshold"`
	Code       string  `json:"code"`
	Severity   string  `json:"severity"`
}

// Alert reads one rule.
func (s AssistantExtractors) Alert(
	ctx context.Context, req application.AssistantExtractRequest, config domain.AIConfig,
) (domain.AlertProposal, error) {
	// The metric list is spelled out because ValidateAlertRule can only answer
	// 「未知指标」 to an invented one, which tells the reader nothing about how to
	// fix it.
	prompt := `从用户这句话里抽出一条告警规则。

输出格式：{"name": "", "metric": "", "comparator": "", "threshold": 0, "code": "", "severity": ""}

metric 只能是以下之一：
- holding_price_abs：某个持仓的最新价与阈值比（需要 code）
- holding_price_pct：某个持仓今日涨跌幅（需要 code）
- holding_gain_pct：某个持仓相对自身成本的累计盈亏，即止盈止损（需要 code）
- portfolio_price_pct：整个组合按金额加权的今日涨跌幅
- portfolio_gain_pct：整个组合相对总成本的累计盈亏
- portfolio_drawdown_pct：组合当前距历史峰值的回撤（正数）
- industry_top_weight_pct：穿透基金后单一行业占整个组合的比例

字段要求：
1. comparator 只能是 lt（低于）或 gt（高于）；
2. threshold 带符号：止损/下跌用负数（「跌 15% 提醒」→ -15），回撤用正数；
3. code 只在 metric 需要它时给；
4. severity 只能是 info、warning、critical，用户没说就填 warning；
5. name 用一句能认出来的中文短语，如「茅台跌破 1600」。

` + promptHeader(req)

	var reply alertReply
	if err := s.extractInto(ctx, prompt, config, &reply, "alert"); err != nil {
		return domain.AlertProposal{}, err
	}
	severity := domain.AlertSeverity(strings.TrimSpace(reply.Severity))
	if !severity.Valid() {
		severity = domain.SeverityWarning
	}
	return domain.AlertProposal{Rule: domain.AlertRule{
		Name:       strings.TrimSpace(reply.Name),
		Metric:     domain.AlertMetric(strings.TrimSpace(reply.Metric)),
		Comparator: domain.Comparator(strings.TrimSpace(reply.Comparator)),
		Threshold:  reply.Threshold,
		Code:       strings.TrimSpace(reply.Code),
		Severity:   severity,
		Enabled:    true,
	}}, nil
}

type alertPatchReply struct {
	RuleID    string   `json:"rule_id"`
	RuleName  string   `json:"rule_name"`
	Enabled   *bool    `json:"enabled"`
	Threshold *float64 `json:"threshold"`
}

// AlertPatch reads which existing rule to change, and what about it.
//
// Narrow to two fields on purpose: switching a rule off and moving its threshold
// are what people say in a sentence. Renaming and re-channelling are form work, and
// carrying them here would cost the accuracy that comes from a prompt this short.
func (s AssistantExtractors) AlertPatch(
	ctx context.Context, req application.AssistantExtractRequest, config domain.AIConfig,
) (domain.AlertPatchProposal, error) {
	var rules strings.Builder
	for _, rule := range req.Index.AlertRules {
		state := "已关闭"
		if rule.Enabled {
			state = "已开启"
		}
		fmt.Fprintf(&rules, "- id=%s 名称=%s 当前状态=%s\n", rule.ID, rule.Name, state)
	}
	prompt := `从用户这句话里抽出「要把哪一条已有的告警改成什么」。

输出格式：{"rule_id": "", "rule_name": "", "enabled": true, "threshold": 0}

字段要求：
1. rule_id **只能填下面「这个账户已有的告警规则」里出现过的 id**。认不出是哪一条就留空字符串——留空会让界面问用户，而填错会改掉另一条规则；
2. rule_name 填你认定的那条规则的名字，只用于显示；
3. enabled：用户说「关掉/停用/别再提醒」填 false，说「打开/启用」填 true；**没提到开关就整个省略这个字段**，不要填 false；
4. threshold：用户说了新的阈值就填那个数字（只填数字，不带 % 或元）；没提到就整个省略；
5. 用户想**新建**一条告警而不是改已有的，就把 rule_id 留空并且 enabled/threshold 都省略。

这个账户已有的告警规则：
` + rules.String() + `
` + promptHeader(req)

	var reply alertPatchReply
	if err := s.extractInto(ctx, prompt, config, &reply, "alert patch"); err != nil {
		return domain.AlertPatchProposal{}, err
	}
	patch := domain.AlertPatchProposal{
		RuleID:    strings.TrimSpace(reply.RuleID),
		RuleName:  strings.TrimSpace(reply.RuleName),
		Enabled:   reply.Enabled,
		Threshold: reply.Threshold,
	}
	// A rule id the index never offered points at a rule that is not there, or at
	// somebody else's. Dropped, so the card asks instead of changing the wrong one.
	if patch.RuleID != "" && !knownRule(req.Index, patch.RuleID) {
		patch.RuleID = ""
	}
	return patch, nil
}

// knownRule reports whether an id is one the index actually offered.
func knownRule(index application.AssistantIndex, id string) bool {
	for _, rule := range index.AlertRules {
		if rule.ID == id {
			return true
		}
	}
	return false
}
