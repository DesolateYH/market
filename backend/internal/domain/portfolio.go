package domain

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

var (
	ErrInvalidHolding   = errors.New("持仓数据无效")
	ErrInvalidAIConfig  = errors.New("AI 配置无效")
	ErrUnrecognizedCode = errors.New("无法识别的代码")
	// ErrAIImageUnsupported says the configured model cannot be shown a
	// picture. Its own sentinel because the screenshot importer has to tell
	// that apart from a model that tried and failed: the first is a setting the
	// reader can change, the second is worth retrying.
	ErrAIImageUnsupported = errors.New("当前模型不支持读取图片")
)

type Holding struct {
	Code          string  `json:"code"`
	Name          string  `json:"name,omitempty"`
	Amount        float64 `json:"amount"`
	CostAmount    float64 `json:"cost_amount,omitempty"`
	YesterdayGain float64 `json:"yesterday_gain,omitempty"`
	HoldingGain   float64 `json:"holding_gain,omitempty"`
}

func NewHolding(code string, amount float64) (Holding, error) {
	return NormalizeHolding(Holding{Code: code, Amount: amount})
}

func NormalizeHolding(holding Holding) (Holding, error) {
	normalizedCode := NormalizeCode(holding.Code)
	if normalizedCode == "" {
		return Holding{}, fmt.Errorf("%w：请填写代码", ErrInvalidHolding)
	}
	if len([]rune(normalizedCode)) > MaxCodeRunes {
		return Holding{}, fmt.Errorf("%w：代码不能超过 %d 个字符", ErrInvalidHolding, MaxCodeRunes)
	}
	if tooLong(holding.Name, MaxNameRunes) {
		return Holding{}, fmt.Errorf("%w：名称不能超过 %d 个字符", ErrInvalidHolding, MaxNameRunes)
	}
	if holding.Amount <= 0 || !isFiniteAmount(holding.Amount) {
		return Holding{}, fmt.Errorf("%w：金额必须为正数", ErrInvalidHolding)
	}
	if holding.CostAmount < 0 || !isFiniteAmount(holding.CostAmount) {
		return Holding{}, fmt.Errorf("%w：成本不能为负", ErrInvalidHolding)
	}
	if !isFiniteAmount(holding.YesterdayGain) {
		return Holding{}, fmt.Errorf("%w：昨日收益必须为有效数字", ErrInvalidHolding)
	}
	if !isFiniteAmount(holding.HoldingGain) {
		return Holding{}, fmt.Errorf("%w：持有收益必须为有效数字", ErrInvalidHolding)
	}
	// Finite is not sufficient: amounts get summed across a book and across
	// portfolios, and a sum that reaches +Inf cannot be serialized at all.
	for label, value := range map[string]float64{
		"金额":   holding.Amount,
		"成本":   holding.CostAmount,
		"昨日收益": holding.YesterdayGain,
		"持有收益": holding.HoldingGain,
	} {
		if !withinMoneyRange(value) {
			return Holding{}, fmt.Errorf("%w：%s超出可处理范围（上限 %.0f）", ErrInvalidHolding, label, MaxMoneyAmount)
		}
	}
	holding.Name = strings.TrimSpace(holding.Name)
	holding.Code = normalizedCode
	return holding, nil
}

func isFiniteAmount(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func NormalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func NormalizeTuShareCode(code string) string {
	normalizedCode := NormalizeCode(code)
	return strings.Replace(normalizedCode, ".SS", ".SH", 1)
}

type AIProvider string

const (
	AIProviderOpenAICompatible AIProvider = "openai_compatible"
	AIProviderACP              AIProvider = "acp"
)

type AIACPAgent string

const (
	AIACPAgentCustom     AIACPAgent = "custom"
	AIACPAgentCodex      AIACPAgent = "codex_cli"
	AIACPAgentClaudeCode AIACPAgent = "claude_code_cli"
	AIACPAgentOpenCode   AIACPAgent = "opencode_cli"
)

type ACPConfig struct {
	Agent          AIACPAgent `json:"agent"`
	Command        string     `json:"command"`
	Args           []string   `json:"args"`
	Cwd            string     `json:"cwd"`
	TimeoutSeconds int        `json:"timeout_seconds"`
	AutoApprove    bool       `json:"auto_approve"`
	Model          string     `json:"model"`         // 选中的 model value id，空 = agent 默认
	ThoughtLevel   string     `json:"thought_level"` // 选中的 thought_level value id，空 = agent 默认
}

// ACPProbedOption 是探测 ACP agent 时发现的一个 select 型会话配置项。
type ACPProbedOption struct {
	ID           string           `json:"id"`
	Category     string           `json:"category"` // "model" | "thought_level" | "mode" | ""
	Name         string           `json:"name"`
	CurrentValue string           `json:"current_value"`
	Values       []ACPProbedValue `json:"values"`
}

type ACPProbedValue struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (c ACPConfig) CommandLine() (string, []string) {
	switch c.Agent {
	case AIACPAgentCodex:
		return "npx", []string{"-y", "@zed-industries/codex-acp@0.16.0"}
	case AIACPAgentClaudeCode:
		return "npx", []string{"-y", "@agentclientprotocol/claude-agent-acp@0.70.0"}
	case AIACPAgentOpenCode:
		// opencode 自己就是 ACP agent（`opencode acp`），不经过适配器包，所以这里
		// 没有 npx 回退：PATH 上没有 opencode 就是没装。
		return "opencode", []string{"acp"}
	default:
		return strings.TrimSpace(c.Command), append([]string(nil), c.Args...)
	}
}

// acpDefaultStall 是 agent 完全不出声多久算卡死。
//
// 这个窗口原本是 3 分钟，前提是「会话在干活期间持续推送 session/update，所以静默
// 就等于没在干活」。对 Claude 的 ACP agent 这个前提不成立：它在长推理期间**完全不流
// 式输出**。2026-08-13 实测，一次健康的调仓建议主调用耗时 5m16s，前几分钟一条
// update 都没有，然后一次性吐出 67 条 msg、11KB 正文——3 分钟的窗口正好把还在工作
// 的 agent 杀在中途。
//
// 时间线可以对上：08-05 候选池上线后提示词从 4.7KB 级涨到 30KB+，推理时间随之越过
// 3 分钟，此后每一次调仓建议都失败，报错说 agent 崩溃或登录失效——两者都是好的。
//
// 8 分钟给实测的 5m16s 留了约 50% 余量。真正挂死的进程仍由 Timeout 的绝对上限兜底，
// 只是慢一些才发现；把还在工作的运行杀掉是更贵的错误，它没有任何补救余地。
const acpDefaultStall = 8 * time.Minute

// Timeout 是单次 ACP 调用的绝对上限，只是兜底，不是日常判据——真正抓挂死的是
// StallTimeout。
//
// 这里曾经是唯一的判据，两次被打穿：120s（2026-07-21）和 300s（2026-08-07、
// 08-10 线上 recommendation_run 分别跑了 330s/331s 被砍，而 08-05 那次成功只用了
// 295s）。固定墙钟和「agent 是否还活着」没有任何关系，它只决定一次健康的生成被
// 允许跑多久，所以每次调大都只是把同一堵墙往后挪。改成活性判据后，这个值只需要
// 大到不误伤任何合理的生成即可。
func (c ACPConfig) Timeout() time.Duration {
	if c.TimeoutSeconds <= 0 {
		return 15 * time.Minute
	}
	return time.Duration(c.TimeoutSeconds) * time.Second
}

// StallTimeout 是 agent 连续多久没有推送任何 session/update 就判定为卡死。
// 上限被用户调到比它还小时跟随上限，否则收紧上限反而会让静默检测彻底失效。
func (c ACPConfig) StallTimeout() time.Duration {
	if ceiling := c.Timeout(); ceiling < acpDefaultStall {
		return ceiling
	}
	return acpDefaultStall
}

type AIConfig struct {
	Provider     AIProvider `json:"provider"`
	BaseURL      string     `json:"base_url"`
	APIKey       string     `json:"api_key"`
	ModelName    string     `json:"model_name"`
	TushareToken string     `json:"tushare_token"`
	ACPConfig    ACPConfig  `json:"acp_config"`
}

func (c AIConfig) NormalizedProvider() AIProvider {
	if c.Provider == "" {
		return AIProviderOpenAICompatible
	}
	return c.Provider
}

// ModelLabel 返回当前生效模型的人类可读短名，供只读展示（侧边栏徽章）。
func (c AIConfig) ModelLabel() string {
	switch c.NormalizedProvider() {
	case AIProviderACP:
		switch c.ACPConfig.Agent {
		case AIACPAgentClaudeCode:
			// claude-agent-acp 的 model 选项是别名，不是模型 id：它把别名解析到当下
			// 的阵容（2026-08-27 实测 sonnet→claude-sonnet-5），所以这里只翻译别名，
			// 不再猜测别名背后是哪一代模型——猜错就是在徽章上撒谎。完整模型 id 也被
			// 接受，此时原样显示。
			switch c.ACPConfig.Model {
			case "", "default":
				return "默认（agent 决定）"
			case "opus[1m]":
				return "Opus（1M 上下文）"
			case "sonnet":
				return "Sonnet"
			case "haiku":
				return "Haiku"
			default:
				return c.ACPConfig.Model
			}
		case AIACPAgentCodex:
			if m := strings.TrimSpace(c.ACPConfig.Model); m != "" {
				return m
			}
			return "Codex"
		case AIACPAgentOpenCode:
			// opencode 的 model 选项就是 provider/model（opencode-go/deepseek-v4.1-flash），原样显示。
			if m := strings.TrimSpace(c.ACPConfig.Model); m != "" {
				return m
			}
			return "OpenCode（默认模型）"
		default:
			return "自定义 ACP"
		}
	default:
		if m := strings.TrimSpace(c.ModelName); m != "" {
			return m
		}
		return "未配置"
	}
}

func (c AIConfig) Validate() error {
	switch c.NormalizedProvider() {
	case AIProviderOpenAICompatible:
		if strings.TrimSpace(c.APIKey) == "" {
			return fmt.Errorf("%w：缺少 API Key（请在账号管理 → 配置中填写）", ErrInvalidAIConfig)
		}
		if strings.TrimSpace(c.BaseURL) == "" {
			return fmt.Errorf("%w：缺少 Base URL（请在账号管理 → 配置中填写）", ErrInvalidAIConfig)
		}
	case AIProviderACP:
		command, _ := c.ACPConfig.CommandLine()
		if strings.TrimSpace(command) == "" {
			return fmt.Errorf("%w：缺少 ACP 启动命令（请在账号管理 → 配置中选择 agent 或填写自定义命令）", ErrInvalidAIConfig)
		}
	default:
		return fmt.Errorf("%w：不支持的 provider %q", ErrInvalidAIConfig, c.Provider)
	}
	return nil
}

type AssetQuote struct {
	Source   string `json:"source"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	NetValue string `json:"net_value,omitempty"`
	// AccumulatedNetValue is 累计净值 — net value with distributions added back.
	// NetValue drops by the dividend on a distribution date, so it is the wrong
	// number to compute a return from; this one is comparable across a
	// distribution and matches the series FundNavHistory returns.
	AccumulatedNetValue string  `json:"accumulated_net_value,omitempty"`
	EstimateValue       string  `json:"estimate_value,omitempty"`
	EstimateGrowth      string  `json:"estimate_growth,omitempty"`
	Date                string  `json:"date,omitempty"`
	Price               float64 `json:"price,omitempty"`
	Currency            string  `json:"currency,omitempty"`
	Type                string  `json:"type,omitempty"`
	Summary             string  `json:"summary,omitempty"`
	Close               float64 `json:"close,omitempty"`
	TradeDate           string  `json:"trade_date,omitempty"`
	PctChg              float64 `json:"pct_chg,omitempty"`
	// Performance carries historical period returns for funds, giving the AI
	// trend context beyond the latest snapshot. Nil when unavailable.
	Performance *FundPerformance `json:"performance,omitempty"`
	// Profile carries deeper fund fundamentals (manager, peer ranking, scale,
	// asset allocation, recent net-value curve). Nil when unavailable.
	Profile *FundProfile `json:"profile,omitempty"`
	Error   string       `json:"error,omitempty"`
}

// TodayChangePct is the move the market source itself reports for today, in
// percent. It mirrors the UI's todayChangePct so a 涨跌幅 alert and the 涨跌幅
// column can never disagree: an intraday fund estimate first, then a live price
// against the previous close, and finally a published pct_chg — that one only
// when its stamp really is today, since a Friday close must not read as
// Monday's move. false means the source reports no move for today.
func (q AssetQuote) TodayChangePct(now time.Time) (float64, bool) {
	if growth, ok := parsePctString(q.EstimateGrowth); ok {
		return growth, true
	}
	if isFinite(q.Price) && isFinite(q.Close) && q.Price != 0 && q.Close != 0 {
		return (q.Price - q.Close) / q.Close * 100, true
	}
	if q.PctChg != 0 && isFinite(q.PctChg) && quoteStamp(q) == now.Format("20060102") {
		return q.PctChg, true
	}
	return 0, false
}

// quoteStamp normalizes date/trade_date ("2026-07-28" or "20260728") to YYYYMMDD.
func quoteStamp(q AssetQuote) string {
	for _, raw := range []string{q.Date, q.TradeDate} {
		digits := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, raw)
		if len(digits) == 8 {
			return digits
		}
	}
	return ""
}

func parsePctString(raw string) (float64, bool) {
	trimmed := strings.TrimSuffix(strings.TrimSpace(raw), "%")
	if trimmed == "" {
		return 0, false
	}
	value, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || !isFinite(value) {
		return 0, false
	}
	return value, true
}

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// FundPerformance holds a fund's trailing returns over standard periods, in
// percent (e.g. -12.45 means -12.45%). Sourced from EastMoney pingzhongdata.
type FundPerformance struct {
	Return1M float64 `json:"return_1m"`
	Return3M float64 `json:"return_3m"`
	Return6M float64 `json:"return_6m"`
	Return1Y float64 `json:"return_1y"`
}

// FundProfile holds richer fund fundamentals used to give the AI broader
// context. All fields are best-effort; zero/empty values mean unavailable.
type FundProfile struct {
	Manager         string               `json:"manager,omitempty"`          // 现任基金经理
	ManagerTenure   string               `json:"manager_tenure,omitempty"`   // 任职时长
	ManagerStar     int                  `json:"manager_star,omitempty"`     // 经理评级(0-5)
	RankInCategory  int                  `json:"rank_in_category,omitempty"` // 同类排名(名次)
	CategoryTotal   int                  `json:"category_total,omitempty"`   // 同类基金总数
	RankDate        string               `json:"rank_date,omitempty"`        // 排名日期
	ScaleYi         float64              `json:"scale_yi,omitempty"`         // 最新规模(亿元)
	ScaleDate       string               `json:"scale_date,omitempty"`       // 规模统计日期
	AssetAllocation *FundAssetAllocation `json:"asset_allocation,omitempty"` // 最新资产配置
	NetValueTrend   []FundNetValuePoint  `json:"net_value_trend,omitempty"`  // 近期单位净值走势
}

// FundAssetAllocation is a fund's most recent asset split, in percent of NAV.
type FundAssetAllocation struct {
	Date     string  `json:"date"`
	StockPct float64 `json:"stock_pct"` // 股票占净比
	BondPct  float64 `json:"bond_pct"`  // 债券占净比
	CashPct  float64 `json:"cash_pct"`  // 现金占净比
}

// FundNetValuePoint is one day of a fund's unit net value curve.
type FundNetValuePoint struct {
	Date     string  `json:"date"`
	NetValue float64 `json:"net_value"`
}

type AnalyzedHolding struct {
	Code       string     `json:"code"`
	Amount     float64    `json:"amount"`
	Allocation float64    `json:"allocation"`
	Quote      AssetQuote `json:"quote"`
	// TodayChangePct is today's move in percent, lifted out of the quote so a
	// prompt does not have to derive it from three different fields. nil = the
	// source reported no move for today, which is not the same as a flat day.
	TodayChangePct *float64 `json:"today_change_pct,omitempty"`
}

type PortfolioSummary struct {
	TotalAmount   float64 `json:"total_amount"`
	HoldingsCount int     `json:"holdings_count"`
}

type PortfolioAnalysis struct {
	Report   string            `json:"report"`
	Summary  PortfolioSummary  `json:"summary"`
	Holdings []AnalyzedHolding `json:"holdings"`
	// LookThrough is what the funds actually hold underneath, when it could be
	// resolved. Nil means it could not be — the prompt says so explicitly rather
	// than letting the model fill the silence.
	LookThrough *LookThroughResult `json:"look_through,omitempty"`
	// IndustryMix is where the money sits by industry, funds seen through. Nil
	// means it could not be worked out; the prompt says so rather than letting
	// the model infer sectors from fund names, which is exactly what it does
	// when left to itself.
	IndustryMix *IndustryMix `json:"industry_mix,omitempty"`
	// Ledger is what the account already did in this book: cost history and money
	// already banked, per code. Nil for a quick analysis, which has no portfolio
	// and therefore no ledger — the prompt says so rather than letting the model
	// narrate a trading history it cannot see.
	Ledger *LedgerBasis `json:"ledger,omitempty"`
	// MarketContext is the room the book is sitting in: where the broad market
	// stands and where the day's money went. Nil means it could not be read, and
	// the prompt says so — a report that calls a position risky or a drawdown a
	// buying opportunity is making a claim about the market, and without this it
	// was making it from the holdings alone.
	MarketContext *MarketContext `json:"market_context,omitempty"`
	// Mode is how the report was produced; Debate carries the two sides when it
	// was an argument. Nil Debate with Mode=debate means the debate was attempted
	// and fell back — the warnings say why.
	Mode          AnalysisMode      `json:"mode,omitempty"`
	Debate        *DebateTranscript `json:"debate,omitempty"`
	Warnings      []string          `json:"warnings"`
	DataSources   []string          `json:"data_sources"`
	SourceResults []SourceResult    `json:"source_results"`
	GeneratedAt   time.Time         `json:"generated_at"`
}
