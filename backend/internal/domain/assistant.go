package domain

import (
	"fmt"
	"math"
	"time"
)

// ProposalKind is the one write an assistant turn is asking for.
//
// Discriminated rather than a bag of optional fields: a proposal that could be
// read as two different writes is a proposal nobody can confirm safely.
type ProposalKind string

const (
	ProposalAddTrade       ProposalKind = "add_trade"
	ProposalPatchHoldings  ProposalKind = "patch_holdings"
	ProposalWatchlistAdd   ProposalKind = "watchlist_add"
	ProposalCreateAlert    ProposalKind = "create_alert"
	ProposalPatchAlert     ProposalKind = "patch_alert"
	ProposalImportHoldings ProposalKind = "import_holdings"
)

var proposalKindLabels = map[ProposalKind]string{
	ProposalAddTrade:       "记一笔流水",
	ProposalPatchHoldings:  "改持仓里的数",
	ProposalWatchlistAdd:   "加进观察名单",
	ProposalCreateAlert:    "建一条告警",
	ProposalPatchAlert:     "改一条已有的告警",
	ProposalImportHoldings: "从截图导入持仓",
}

// Label is what the card shows as 「我理解成：…」. A misread intent has to be
// visible at a glance, because that is the whole safety net behind letting a
// model propose writes.
func (k ProposalKind) Label() string {
	if label, ok := proposalKindLabels[k]; ok {
		return label
	}
	return string(k)
}

// TradeProposal mirrors application.TradeCommand at the proposal boundary.
type TradeProposal struct {
	Code      string    `json:"code"`
	Name      string    `json:"name,omitempty"`
	Side      TradeSide `json:"side"`
	TradeDate string    `json:"trade_date"`
	Amount    float64   `json:"amount"`
	// Shares is nil when the user did not say. Never 0 in that case: the ledger
	// treats a missing share count as unknown, not as zero shares.
	Shares *float64 `json:"shares,omitempty"`
	Fee    float64  `json:"fee,omitempty"`
	Note   string   `json:"note,omitempty"`
}

// HoldingPatch is one row's change. A nil pointer means "leave this alone",
// which is why every field is a pointer: 0 is a value a user may genuinely want.
type HoldingPatch struct {
	Code string `json:"code"`
	// Remove drops the row. Mutually exclusive with the value fields.
	Remove bool `json:"remove,omitempty"`
	// Add opens a new row for a code the book does not hold yet.
	//
	// Declared rather than inferred from 「this code is not in the book」: a mistyped
	// code would then quietly become a new position instead of an error, and the
	// difference between 「加进来」 and 「改成」 is exactly what the sentence says.
	Add        bool     `json:"add,omitempty"`
	Amount     *float64 `json:"amount,omitempty"`
	CostAmount *float64 `json:"cost_amount,omitempty"`
	// Name rides along on an added row, because a new position with no name reads as
	// a bare code in every table. Ignored when changing an existing row — that row
	// already has whatever name the app resolved for it.
	Name string `json:"name,omitempty"`
}

type HoldingsProposal struct {
	Patches []HoldingPatch `json:"patches"`
	// CashAmount is nil unless the turn asked to change the cash line.
	CashAmount *float64 `json:"cash_amount,omitempty"`
}

// WatchlistProposal adds items. WatchlistID empty means a new list named Name.
type WatchlistProposal struct {
	WatchlistID string          `json:"watchlist_id,omitempty"`
	Name        string          `json:"name"`
	Items       []WatchlistItem `json:"items"`
}

type AlertProposal struct {
	Rule AlertRule `json:"rule"`
}

// AlertPatchProposal changes an alert rule that already exists.
//
// It exists because the app kept telling people to do it: refusing a duplicate rule
// says 「改那条就行」, and 「把那条回撤提醒关掉」 was the one thing the drawer could
// not do about an alert it could create.
//
// Narrow on purpose. Switching a rule off and moving its threshold are what anyone
// asks for in a sentence; renaming, re-channelling and re-scoping are form work,
// and widening this would trade the extraction accuracy that comes from a narrow
// prompt for cases nobody says out loud.
type AlertPatchProposal struct {
	// RuleID must be one the account index offered. A model inventing one would be
	// pointing at a rule that is not there — or worse, at somebody else's.
	RuleID string `json:"rule_id"`
	// RuleName is carried for the card only, so it can say which rule this is
	// without a second lookup. Never used to identify one.
	RuleName string `json:"rule_name,omitempty"`
	// Enabled and Threshold are nil when the sentence did not ask to change them.
	// A bool that defaults to false would switch off every rule it touched.
	Enabled   *bool    `json:"enabled,omitempty"`
	Threshold *float64 `json:"threshold,omitempty"`
	// Before is what the rule says now, filled in by the server so the card can show
	// before/after like every other write in this app.
	BeforeEnabled   *bool    `json:"before_enabled,omitempty"`
	BeforeThreshold *float64 `json:"before_threshold,omitempty"`
}

// ImportProposal is a pointer into the existing import preview, not an inline
// diff: name-to-code matching has candidates, confidence and a manual override,
// and redoing that in a chat bubble would be a worse version of a UI that works.
type ImportProposal struct {
	ImportID   string `json:"import_id"`
	Recognized int    `json:"recognized"`
	// Warnings is the import preview's own segmented report, passed through
	// verbatim — 「12 个持仓，其中 2 段没认出来」 already has wording, and inventing
	// a second count here would be a second answer to the same question.
	Warnings []string `json:"warnings,omitempty"`
}

// Proposal is one write the assistant is asking permission for.
//
// It is never stored. The client echoes it back to apply, which revalidates —
// so the client may edit a wrong figure before confirming, and a tampered
// proposal is just a proposal the user edited badly against their own account.
type Proposal struct {
	Kind    ProposalKind `json:"kind"`
	Summary string       `json:"summary"`
	// PortfolioID empty means the turn could not tell which book, and the UI must
	// ask. A model guessing here would write money into the wrong account.
	PortfolioID string              `json:"portfolio_id,omitempty"`
	Trade       *TradeProposal      `json:"trade,omitempty"`
	Holdings    *HoldingsProposal   `json:"holdings,omitempty"`
	Watchlist   *WatchlistProposal  `json:"watchlist,omitempty"`
	Alert       *AlertProposal      `json:"alert,omitempty"`
	AlertPatch  *AlertPatchProposal `json:"alert_patch,omitempty"`
	Import      *ImportProposal     `json:"import,omitempty"`
	// Problems are why this cannot be applied yet, in the domain's own words.
	// Never auto-corrected: the assistant does not get to decide what the user
	// meant, and a friendlier rewording would be a claim the domain did not make.
	Problems []string `json:"problems,omitempty"`
	// Warnings are things worth knowing before confirming that are not reasons to
	// refuse. Separate from Problems because they must not disable the button: two
	// buys of the same amount on the same day are legitimate, so a duplicate can
	// only be pointed out, never blocked.
	Warnings []string `json:"warnings,omitempty"`
}

// ValidateProposal returns every reason a proposal cannot be applied.
//
// book is the portfolio the proposal targets, needed because a holdings patch is
// only meaningful against the rows that exist. Pass the zero Portfolio for kinds
// that do not touch holdings.
func ValidateProposal(p Proposal, book Portfolio, now time.Time) []string {
	problems := []string{}

	payloads := 0
	for _, present := range []bool{
		p.Trade != nil, p.Holdings != nil, p.Watchlist != nil, p.Alert != nil,
		p.AlertPatch != nil, p.Import != nil,
	} {
		if present {
			payloads++
		}
	}
	if payloads > 1 {
		return []string{"这条提案同时带了多种内容，无法确认"}
	}

	// A retired book takes no new writes. It is out of every 「现在持有」 figure the
	// app shows, alert rules hung on it read as enabled and never fire, and its
	// scheduled jobs are skipped — so money recorded here lands somewhere no page
	// reports on. The account index already hides archived books from the model for
	// this reason, but the target book also arrives from the client (the drawer sends
	// whichever book the user is looking at), so hiding them is not the guard.
	//
	// A watchlist is account-wide, and an alert patch writes to a rule rather than
	// into the book — switching off a rule that can no longer fire is exactly what
	// someone would want to do about an archived book. Both pass.
	if book.Archived() && p.Kind != ProposalWatchlistAdd && p.Kind != ProposalPatchAlert {
		return []string{fmt.Sprintf(
			"「%s」已归档，不接受新的写入。要记进这本账，先在组合页取消归档。", book.Name)}
	}

	switch p.Kind {
	case ProposalAddTrade:
		if p.Trade == nil {
			return []string{fmt.Sprintf("这条提案说要「%s」，但没有带流水内容", p.Kind.Label())}
		}
		trade := Trade{
			Code: p.Trade.Code, Name: p.Trade.Name, Side: p.Trade.Side,
			TradeDate: p.Trade.TradeDate, Amount: p.Trade.Amount,
			Shares: p.Trade.Shares, Fee: p.Trade.Fee, Note: p.Trade.Note,
		}
		if _, err := NormalizeTrade(trade, now); err != nil {
			problems = append(problems, err.Error())
		}
	case ProposalPatchHoldings:
		if p.Holdings == nil {
			return []string{fmt.Sprintf("这条提案说要「%s」，但没有带改动内容", p.Kind.Label())}
		}
		if p.PortfolioID == "" || book.ID == "" {
			// Every per-row check below asks 「is this code in the book」, and with no
			// book the answer is 「no」 for all of them — which reads as a fact about
			// the holdings rather than a question the UI still has to ask.
			return []string{"还没有选择要改哪个组合"}
		}
		problems = append(problems, validateHoldingPatches(*p.Holdings, book)...)
	case ProposalWatchlistAdd:
		if p.Watchlist == nil {
			return []string{fmt.Sprintf("这条提案说要「%s」，但没有带名单内容", p.Kind.Label())}
		}
		if len(p.Watchlist.Items) == 0 {
			problems = append(problems, "没有要加入观察名单的标的")
		}
	case ProposalCreateAlert:
		if p.Alert == nil {
			return []string{fmt.Sprintf("这条提案说要「%s」，但没有带规则内容", p.Kind.Label())}
		}
		if err := ValidateAlertRule(p.Alert.Rule); err != nil {
			problems = append(problems, err.Error())
		}
	case ProposalPatchAlert:
		if p.AlertPatch == nil {
			return []string{fmt.Sprintf("这条提案说要「%s」，但没有带改动内容", p.Kind.Label())}
		}
		problems = append(problems, validateAlertPatch(*p.AlertPatch)...)
	case ProposalImportHoldings:
		if p.Import == nil || p.Import.ImportID == "" {
			return []string{"这条导入提案没有对应的识别结果"}
		}
	default:
		return []string{fmt.Sprintf("不认识的提案类型 %q", p.Kind)}
	}
	return problems
}

// validateHoldingPatches checks each row change against the book as it stands.
func validateHoldingPatches(proposal HoldingsProposal, book Portfolio) []string {
	problems := []string{}
	if len(proposal.Patches) == 0 && proposal.CashAmount == nil {
		return []string{"这条提案没有任何要改的东西"}
	}
	if proposal.CashAmount != nil && *proposal.CashAmount < 0 {
		problems = append(problems, "现金不能为负")
	}

	// The same code may occupy more than one row, and a per-code patch would hit
	// both — the shape of the bug that once doubled a whole book. Refuse rather
	// than pick a row.
	rows := map[string]int{}
	for _, h := range book.Holdings {
		rows[NormalizeCode(h.Code)]++
	}
	// Two patches for one code have no answer to 「which wins」: the apply indexes
	// patches by code, so the later one silently overwrites the earlier.
	patched := map[string]bool{}

	for _, patch := range proposal.Patches {
		code := NormalizeCode(patch.Code)
		if code == "" {
			problems = append(problems, "有一行改动没有代码，无法确认")
			continue
		}
		if patched[code] {
			problems = append(problems, fmt.Sprintf("%s 有两条改动，说不清哪一条算——请只留一条", patch.Code))
			continue
		}
		patched[code] = true

		if patch.Add && patch.Remove {
			problems = append(problems, fmt.Sprintf("%s 既要新增又要删除，无法确认", patch.Code))
			continue
		}
		if patch.Add {
			if rows[code] > 0 {
				// A second row for the same code is the shape amortization and
				// mark-to-market both refuse to work on.
				problems = append(problems, fmt.Sprintf(
					"%s 已经在持仓里了——要改它的数就说「改成多少」，新增会让同一个代码占两行", patch.Code))
				continue
			}
			if patch.Amount == nil {
				problems = append(problems, fmt.Sprintf("%s 是新增的一行，必须给金额", patch.Code))
				continue
			}
		} else {
			switch {
			case rows[code] == 0:
				problems = append(problems, fmt.Sprintf("这个组合里没有 %s，改不了——要新增一行就说「加进来」", patch.Code))
				continue
			case rows[code] > 1:
				problems = append(problems, fmt.Sprintf("%s 在持仓里有多行，改动没法对应到某一行——请先把它们合并", patch.Code))
				continue
			}
			if patch.Remove {
				if patch.Amount != nil || patch.CostAmount != nil {
					problems = append(problems, fmt.Sprintf("%s 既要删除又要改数值，无法确认", patch.Code))
				}
				continue
			}
			if patch.Amount == nil && patch.CostAmount == nil {
				problems = append(problems, fmt.Sprintf("%s 没有任何要改的数值", patch.Code))
				continue
			}
		}
		// A holding of 0 is rejected by NormalizeHolding, so the card has to say so
		// here. Otherwise it reads as confirmable and the write fails on click.
		if patch.Amount != nil && *patch.Amount <= 0 {
			problems = append(problems, fmt.Sprintf(
				"%s 的金额必须大于 0——要清掉这一行请用删除", patch.Code))
		}
		if patch.CostAmount != nil && *patch.CostAmount < 0 {
			problems = append(problems, fmt.Sprintf("%s 的成本不能为负", patch.Code))
		}
	}
	return problems
}

// validateAlertPatch checks a change to an existing rule.
//
// A patch that changes nothing is refused rather than applied as a no-op: the card
// would offer a confirm button that does nothing, which reads as a change being
// made. Refusing it also catches the commonest misread — 「那条提醒怎么样」 being
// taken as a request to alter it.
func validateAlertPatch(patch AlertPatchProposal) []string {
	problems := []string{}
	if patch.RuleID == "" {
		problems = append(problems, "没认出要改哪一条告警——说一下它的名字")
		return problems
	}
	if patch.Enabled == nil && patch.Threshold == nil {
		return []string{"这条提案没有说要把这条告警改成什么（可以说开启/关闭，或换一个阈值）"}
	}
	// ValidateAlertRule places no bound on a threshold — the metrics range from a
	// price to a percentage — so the only thing to reject is a number that is not
	// one. A NaN would make every comparison false and the rule would go quiet
	// without ever looking broken.
	if patch.Threshold != nil && (math.IsNaN(*patch.Threshold) || math.IsInf(*patch.Threshold, 0)) {
		problems = append(problems, "阈值不是一个有效的数字")
	}
	// An enable/disable that matches what the rule already says would report a
	// change nobody made.
	if patch.Enabled != nil && patch.BeforeEnabled != nil && *patch.Enabled == *patch.BeforeEnabled {
		state := "关闭"
		if *patch.Enabled {
			state = "开启"
		}
		problems = append(problems, "这条告警已经是"+state+"状态了")
	}
	if patch.Threshold != nil && patch.BeforeThreshold != nil && *patch.Threshold == *patch.BeforeThreshold {
		problems = append(problems, "阈值和现在一样，没有要改的")
	}
	return problems
}
