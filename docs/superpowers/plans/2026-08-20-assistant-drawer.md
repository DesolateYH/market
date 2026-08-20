# AI 助手抽屉 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 一个全局聊天抽屉，用对话完成录入与维护数据（截图→持仓、记流水、改持仓、观察名单、告警），模型只提案、每笔确认。

**Architecture:** 先用一次便宜的纯文本路由调用定意图，再交给该意图自己的窄抽取器。抽取器产出一个 `domain.Proposal`（可辨识联合），服务端用 domain 规则校验并把失败原文放进 `problems`，前端渲染可编辑卡片（改动前的值由卡片现读当前账本，不冻结在提案里），确认后 `POST /assistant/apply` 重新校验并调用**表单走的同一个 service**。助手因此没有自己的写入路径。提案与会话都不落库。

**Tech Stack:** Go 1.24（后端，DDD 分层：domain / application / infrastructure / interfaces·http）、React 19 + Vite 8 + TypeScript 6 + Tailwind v4 + shadcn/ui + @tanstack/react-query（前端）、vitest + @testing-library（前端测试）。

## Global Constraints

- 设计文档：`docs/superpowers/specs/2026-08-20-assistant-drawer-design.md`。任何与它冲突的地方以它为准。
- **助手不得直接调用任何 repository**。所有写入必须经由既有 application service：`TradeService.Create`、`PortfolioManagementService.Update`、`WatchlistService.Create` / `Update`、`AlertService.CreateRule`、`PortfolioImportService`。Task 6 有扫描测试钉住这条。
- **模型永不写库**。抽取器只产出 `domain.Proposal`；只有 `POST /api/assistant/apply` 会写，且它先重新校验。
- **`problems` 不自动纠正**：校验失败时把 domain 自己的中文错误原文放进 `problems`，不改写措辞，不猜用户想要什么。
- **歧义不许猜**：账本不明确时 `PortfolioID` 留空字符串，由前端出选择器。
- 用户可见的错误信息一律中文（`internal/application/error_language_test.go` 会扫描 `errors.New` 的哨兵）。
- 后端命令：`cd backend && test -z "$(gofmt -l .)" && $HOME/sdk/go1.24.3/bin/go vet ./... && $HOME/sdk/go1.24.3/bin/go test -count=1 -p 2 ./...`（`go` 必须绝对路径）。
- 前端命令：`cd frontend && export PATH=$HOME/.nvm/versions/node/v20.20.0/bin:$PATH`，然后 `node ./node_modules/.bin/tsc -b`（**必须 `-b`，`--noEmit` 覆盖不全**）、`node ./node_modules/.bin/eslint .`、`node ./node_modules/.bin/vitest run`。两个测试套件**不要并行跑**（会互相拖到超时）。
- 前端每个多用例组件测试文件必须自带 `afterEach(() => cleanup())`（vitest 配的是 `globals: false` 且 setup 里没有自动 cleanup）。
- 不改 `deploy/` 下任何东西。

---

## File Structure

**后端新建**

| 文件 | 职责 |
|---|---|
| `backend/internal/domain/assistant.go` | `Proposal` 信封、五个负载类型、`ValidateProposal` |
| `backend/internal/domain/assistant_test.go` | 上者的表驱动测试 |
| `backend/internal/application/assistant_index.go` | 紧凑账户索引（模型看到的全部上下文） |
| `backend/internal/application/assistant_service.go` | `Turn`：路由 → 抽取器 → 校验 → 返回；端口定义 |
| `backend/internal/application/assistant_apply.go` | `Apply`：重新校验 → 分派到既有 service |
| `backend/internal/application/assistant_scope_test.go` | 扫描守卫：assistant 不得直接碰 repository |
| `backend/internal/infrastructure/ai/assistant_router.go` | 意图路由（纯文本调用） |
| `backend/internal/infrastructure/ai/assistant_structurers.go` | 四个窄抽取器（trade / holdings / watchlist / alert） |
| `backend/internal/infrastructure/ai/assistant_vision.go` | 第五个抽取器：交易确认截图 → 流水提案（Task 11） |
| `backend/internal/interfaces/http/handlers_assistant.go` | 两个端点 |

**后端修改**

| 文件 | 改动 |
|---|---|
| `backend/internal/interfaces/http/router.go` | `RouterArgs` 加 `AssistantHandler`；两条路由 + 单独限流常量；Task 11 再给 `/turn` 加体积上限并放开 multipart |
| `backend/main.go` | 装配 assistant service（Task 7）；Task 11 再接上图片那条链路 |
| `backend/internal/application/assistant_service.go` | Task 11 追加图片入口（`TurnWithImage`） |
| `backend/internal/application/assistant_route.go` | Task 11 给 `AssistantRouteRequest` 加 `HasImage` |
| `backend/internal/infrastructure/ai/assistant_router.go` | Task 11 在 prompt 里带上「本轮附带了一张图片」 |

**前端新建**

| 文件 | 职责 |
|---|---|
| `frontend/src/lib/assistant-api.ts` | 类型 + `assistantTurn` / `assistantApply` |
| `frontend/src/lib/assistant-history.ts` | localStorage 会话历史（含裁剪） |
| `frontend/src/lib/assistant-open.ts` | 打开抽屉的 window 事件（照 `command-palette-open.ts` 的形状） |
| `frontend/src/components/assistant/fields.tsx` | `NumField`：把「没说」和 0 分开的数字输入 |
| `frontend/src/components/assistant/ProposalCard.tsx` | 信封渲染 + 按 kind 分派 + 账本选择器 + 确认 |
| `frontend/src/components/assistant/TradeProposalFields.tsx` | 可编辑的流水字段 |
| `frontend/src/components/assistant/HoldingsProposalFields.tsx` | 持仓改动，改动前的值现读当前账本 |
| `frontend/src/components/assistant/SimpleProposalFields.tsx` | 观察名单 + 告警 + 导入深链 |
| `frontend/src/components/assistant/AssistantDrawer.tsx` | 抽屉外壳：开关、消息流、输入、图片上传 |

**前端修改**

| 文件 | 改动 |
|---|---|
| `frontend/src/layouts/AppLayout.tsx` | header 加一个触发按钮，在 `<TaskCenter />` 旁挂 `<AssistantDrawer />` |
| `frontend/src/lib/assistant-api.ts` | Task 12 追加 `assistantTurnWithImage` |
| `frontend/src/components/PortfolioScreenshotImport.tsx` | Task 12：认领 URL 上带来的 `?import=`（深链落点） |
| `frontend/src/pages/PortfolioDetailPage.tsx:667` | Task 13 移除 `<AskPanel portfolioId={id!} />` |

**仓库根**：`README.md` 由 Task 13 补两小节。

`frontend/src/components/AskPanel.tsx` 与其测试**保留不动**（Task 13 只摘掉挂载点，组件本身留给下一期的账户级问答复用）。

---

### Task 1: 提案信封与 domain 校验

**Files:**
- Create: `backend/internal/domain/assistant.go`
- Test: `backend/internal/domain/assistant_test.go`

**Interfaces:**
- Consumes: 既有 `domain.TradeSide`、`domain.WatchlistItem`、`domain.AlertRule`、`domain.Portfolio`、`domain.NormalizeTrade`、`domain.ValidateAlertRule`、`domain.NormalizeCode`
- Produces: `domain.ProposalKind` 及五个常量、`domain.Proposal`、`domain.TradeProposal`、`domain.HoldingPatch`、`domain.HoldingsProposal`、`domain.WatchlistProposal`、`domain.AlertProposal`、`domain.ImportProposal`、`func domain.ValidateProposal(p Proposal, book Portfolio, now time.Time) []string`

- [ ] **Step 1: 写失败的测试**

创建 `backend/internal/domain/assistant_test.go`：

```go
package domain

import (
	"strings"
	"testing"
	"time"
)

func testNow() time.Time { return time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC) }

func bookWith(holdings ...Holding) Portfolio {
	return Portfolio{ID: "p1", Name: "主组合", Holdings: holdings}
}

func shares(v float64) *float64 { return &v }
func amount(v float64) *float64 { return &v }

// 信封必须自证一致：kind 说是流水，负载就得是流水。一个 kind 与负载不符的提案是
// 抽取器出了 bug，绝不能让它走到 apply。
func TestValidateProposalRejectsAKindWithoutItsPayload(t *testing.T) {
	problems := ValidateProposal(Proposal{Kind: ProposalAddTrade}, bookWith(), testNow())
	if len(problems) == 0 {
		t.Fatal("a trade proposal with no trade payload was accepted")
	}
	if !strings.Contains(strings.Join(problems, " "), "记一笔流水") {
		t.Fatalf("problems = %v", problems)
	}
}

func TestValidateProposalRejectsTwoPayloads(t *testing.T) {
	p := Proposal{
		Kind:  ProposalAddTrade,
		Trade: &TradeProposal{Code: "110022", Side: TradeSideBuy, TradeDate: "2026-08-19", Amount: 1000},
		Alert: &AlertProposal{},
	}
	if problems := ValidateProposal(p, bookWith(), testNow()); len(problems) == 0 {
		t.Fatal("a proposal carrying two payloads was accepted")
	}
}

// 校验复用 domain 自己那套规则，并把它的原话放进 problems——助手不许编一句更好听
// 但不准的解释。
func TestValidateProposalUsesTheDomainsOwnTradeError(t *testing.T) {
	p := Proposal{
		Kind:  ProposalAddTrade,
		Trade: &TradeProposal{Code: "110022", Side: TradeSideBuy, TradeDate: "2026-08-19", Amount: 0},
	}
	problems := ValidateProposal(p, bookWith(), testNow())
	if len(problems) != 1 {
		t.Fatalf("problems = %v", problems)
	}
	// NormalizeTrade 对金额为 0 的原话里有「金额」。
	if !strings.Contains(problems[0], "金额") {
		t.Fatalf("problem %q does not carry the domain's wording", problems[0])
	}
}

func TestValidateProposalAcceptsAGoodTrade(t *testing.T) {
	p := Proposal{
		Kind: ProposalAddTrade,
		Trade: &TradeProposal{
			Code: "110022", Name: "易方达消费", Side: TradeSideBuy,
			TradeDate: "2026-08-19", Amount: 1000, Shares: shares(500), Fee: 1.5,
		},
	}
	if problems := ValidateProposal(p, bookWith(), testNow()); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
}

// 改持仓只能改这本账里真有的行。改一个不存在的代码，要么是模型读错了账本，要么是
// 它把「加一行」说成了「改一行」——两种都得让人看见。
func TestValidateProposalRejectsAPatchForACodeTheBookDoesNotHold(t *testing.T) {
	p := Proposal{
		Kind:     ProposalPatchHoldings,
		Holdings: &HoldingsProposal{Patches: []HoldingPatch{{Code: "005827", Amount: amount(4000)}}},
	}
	problems := ValidateProposal(p, bookWith(Holding{Code: "110022", Amount: 10000}), testNow())
	if len(problems) != 1 || !strings.Contains(problems[0], "005827") {
		t.Fatalf("problems = %v", problems)
	}
}

// 同一个代码在持仓表里可能占多行，而按代码改会同时命中两行——和 MarkToMarket 里
// 那个让整本账翻倍的 bug 是同一个形状，所以这里直接拒。
func TestValidateProposalRejectsAPatchOnADuplicatedCode(t *testing.T) {
	book := bookWith(
		Holding{Code: "110022", Amount: 6000},
		Holding{Code: "110022", Amount: 4000},
	)
	p := Proposal{
		Kind:     ProposalPatchHoldings,
		Holdings: &HoldingsProposal{Patches: []HoldingPatch{{Code: "110022", Amount: amount(11000)}}},
	}
	problems := ValidateProposal(p, book, testNow())
	if len(problems) != 1 || !strings.Contains(problems[0], "多行") {
		t.Fatalf("problems = %v", problems)
	}
}

func TestValidateProposalRejectsANegativeAmount(t *testing.T) {
	p := Proposal{
		Kind:     ProposalPatchHoldings,
		Holdings: &HoldingsProposal{Patches: []HoldingPatch{{Code: "110022", Amount: amount(-1)}}},
	}
	problems := ValidateProposal(p, bookWith(Holding{Code: "110022", Amount: 10000}), testNow())
	if len(problems) == 0 {
		t.Fatal("a negative amount was accepted")
	}
}

// 一个什么都不改的 patch 是抽取器空转，不该让用户去点一个没有效果的确认。
func TestValidateProposalRejectsAnEmptyPatch(t *testing.T) {
	p := Proposal{
		Kind:     ProposalPatchHoldings,
		Holdings: &HoldingsProposal{Patches: []HoldingPatch{{Code: "110022"}}},
	}
	problems := ValidateProposal(p, bookWith(Holding{Code: "110022", Amount: 10000}), testNow())
	if len(problems) == 0 {
		t.Fatal("a patch that changes nothing was accepted")
	}
}

func TestValidateProposalUsesTheDomainsOwnAlertError(t *testing.T) {
	p := Proposal{Kind: ProposalCreateAlert, Alert: &AlertProposal{Rule: AlertRule{PortfolioID: "p1"}}}
	problems := ValidateProposal(p, bookWith(), testNow())
	if len(problems) == 0 || !strings.Contains(problems[0], "规则名称") {
		t.Fatalf("problems = %v", problems)
	}
}

func TestValidateProposalRejectsAnEmptyWatchlistAdd(t *testing.T) {
	p := Proposal{Kind: ProposalWatchlistAdd, Watchlist: &WatchlistProposal{Name: "候选池"}}
	if problems := ValidateProposal(p, bookWith(), testNow()); len(problems) == 0 {
		t.Fatal("a watchlist proposal with no items was accepted")
	}
}

func TestValidateProposalAcceptsAWatchlistAdd(t *testing.T) {
	p := Proposal{
		Kind:      ProposalWatchlistAdd,
		Watchlist: &WatchlistProposal{Name: "候选池", Items: []WatchlistItem{{Code: "600519"}}},
	}
	if problems := ValidateProposal(p, bookWith(), testNow()); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
}

// 导入提案只是一条深链，没有可编辑的钱，所以它唯一要校验的是那个 id 在不在。
func TestValidateProposalRejectsAnImportWithoutAnID(t *testing.T) {
	p := Proposal{Kind: ProposalImportHoldings, Import: &ImportProposal{Recognized: 12}}
	if problems := ValidateProposal(p, bookWith(), testNow()); len(problems) == 0 {
		t.Fatal("an import proposal with no import id was accepted")
	}
}

func TestValidateProposalRejectsAnUnknownKind(t *testing.T) {
	if problems := ValidateProposal(Proposal{Kind: "delete_everything"}, bookWith(), testNow()); len(problems) == 0 {
		t.Fatal("an unknown kind was accepted")
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `cd backend && $HOME/sdk/go1.24.3/bin/go test -count=1 -run TestValidateProposal ./internal/domain/`
Expected: FAIL，`undefined: ValidateProposal`（以及各类型未定义）

- [ ] **Step 3: 写实现**

创建 `backend/internal/domain/assistant.go`：

```go
package domain

import (
	"fmt"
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
	ProposalImportHoldings ProposalKind = "import_holdings"
)

var proposalKindLabels = map[ProposalKind]string{
	ProposalAddTrade:       "记一笔流水",
	ProposalPatchHoldings:  "改持仓里的数",
	ProposalWatchlistAdd:   "加进观察名单",
	ProposalCreateAlert:    "建一条告警",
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
	Remove     bool     `json:"remove,omitempty"`
	Amount     *float64 `json:"amount,omitempty"`
	CostAmount *float64 `json:"cost_amount,omitempty"`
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
	PortfolioID string             `json:"portfolio_id,omitempty"`
	Trade       *TradeProposal     `json:"trade,omitempty"`
	Holdings    *HoldingsProposal  `json:"holdings,omitempty"`
	Watchlist   *WatchlistProposal `json:"watchlist,omitempty"`
	Alert       *AlertProposal     `json:"alert,omitempty"`
	Import      *ImportProposal    `json:"import,omitempty"`
	// Problems are why this cannot be applied yet, in the domain's own words.
	// Never auto-corrected: the assistant does not get to decide what the user
	// meant, and a friendlier rewording would be a claim the domain did not make.
	Problems []string `json:"problems,omitempty"`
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
		p.Trade != nil, p.Holdings != nil, p.Watchlist != nil, p.Alert != nil, p.Import != nil,
	} {
		if present {
			payloads++
		}
	}
	if payloads > 1 {
		return []string{"这条提案同时带了多种内容，无法确认"}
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
	for _, patch := range proposal.Patches {
		code := NormalizeCode(patch.Code)
		switch {
		case rows[code] == 0:
			problems = append(problems, fmt.Sprintf("这本账里没有 %s，改不了", patch.Code))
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
		if patch.Amount != nil && *patch.Amount < 0 {
			problems = append(problems, fmt.Sprintf("%s 的金额不能为负", patch.Code))
		}
		if patch.CostAmount != nil && *patch.CostAmount < 0 {
			problems = append(problems, fmt.Sprintf("%s 的成本不能为负", patch.Code))
		}
	}
	return problems
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `cd backend && gofmt -w . && $HOME/sdk/go1.24.3/bin/go test -count=1 -run 'TestValidateProposal' ./internal/domain/`
Expected: PASS（13 个用例）

如果 `TestValidateProposalUsesTheDomainsOwnTradeError` 或 `...OwnAlertError` 因为断言的关键词与 domain 实际措辞不符而失败，**改测试里的关键词去贴 domain 的原话**，不要改 domain 的措辞——那句话是给用户看的，已经定稿。

- [ ] **Step 5: 全包回归 + 提交**

Run: `cd backend && test -z "$(gofmt -l .)" && $HOME/sdk/go1.24.3/bin/go vet ./... && $HOME/sdk/go1.24.3/bin/go test -count=1 -p 2 ./... 2>&1 | grep -E "^(FAIL|---)"`
Expected: 无输出

```bash
git add backend/internal/domain/assistant.go backend/internal/domain/assistant_test.go
git commit -m "feat(assistant): the proposal envelope, validated by the domain's own rules

A proposal is one write the assistant asks permission for. Discriminated by kind
rather than a bag of optional fields, because a proposal that reads as two
different writes is one nobody can confirm safely.

Validation reuses NormalizeTrade and ValidateAlertRule and puts their own Chinese
wording into problems. The assistant does not get to reword them: a friendlier
explanation would be a claim the domain never made.

Two refusals worth naming. A patch on a code the book does not hold means the
model read the wrong book or called an addition an edit — both need seeing. A
patch on a code occupying two rows is refused outright: per-code changes would
hit both rows, which is the shape of the bug that once doubled a whole book."
```

---

### Task 2: 紧凑账户索引

模型能看到的全部上下文。索引而不是完整快照：压 token，也让「模型看不到别人的账户」由服务端按 `currentUserID` 拼出来保证。

**Files:**
- Create: `backend/internal/application/assistant_index.go`
- Create: `backend/internal/application/assistant_service.go`（骨架，Task 8 填 `Turn`）
- Test: `backend/internal/application/assistant_index_test.go`

**Interfaces:**
- Consumes: `domain.Portfolio`、`domain.Watchlist`、`domain.AlertRule`、`domain.NormalizeCode`、`domain.Portfolio.Archived()`
- Produces:
  - `type AssistantBook struct { ID, Name string; Codes []string }`
  - `type AssistantIndex struct { Books []AssistantBook; Watchlists, AlertRules []string; Truncated bool }`
  - `type AssistantPortfolios interface { List(ctx context.Context, userID string) ([]domain.Portfolio, error) }`
  - `type AssistantWatchlists interface { List(ctx context.Context, userID string) ([]domain.Watchlist, error) }`
  - `type AssistantAlerts interface { ListRules(ctx context.Context, userID, portfolioID string) ([]domain.AlertRule, error) }`
  - `type AssistantServiceArgs struct { Portfolios AssistantPortfolios; Watchlists AssistantWatchlists; Alerts AssistantAlerts }`
  - `func NewAssistantService(args AssistantServiceArgs) *AssistantService`
  - `func (s *AssistantService) buildIndex(ctx context.Context, userID string) AssistantIndex`
  - `const assistantIndexCodeCap = 200`

- [ ] **Step 1: 写失败的测试**

创建 `backend/internal/application/assistant_index_test.go`：

```go
package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type stubAssistantPortfolios struct {
	books []domain.Portfolio
	err   error
}

func (s stubAssistantPortfolios) List(context.Context, string) ([]domain.Portfolio, error) {
	return s.books, s.err
}

type stubAssistantWatchlists struct {
	lists []domain.Watchlist
	err   error
}

func (s stubAssistantWatchlists) List(context.Context, string) ([]domain.Watchlist, error) {
	return s.lists, s.err
}

type stubAssistantAlerts struct {
	rules []domain.AlertRule
	err   error
}

func (s stubAssistantAlerts) ListRules(context.Context, string, string) ([]domain.AlertRule, error) {
	return s.rules, s.err
}

func indexService(books []domain.Portfolio, lists []domain.Watchlist, rules []domain.AlertRule) *AssistantService {
	return NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: books},
		Watchlists: stubAssistantWatchlists{lists: lists},
		Alerts:     stubAssistantAlerts{rules: rules},
	})
}

func assistantArchivedAt() time.Time { return time.Unix(1700000000, 0).UTC() }

func TestBuildIndexNamesTheBooksAndWhatTheyHold(t *testing.T) {
	idx := indexService(
		[]domain.Portfolio{{ID: "p1", Name: "主组合", Holdings: []domain.Holding{
			{Code: "110022"}, {Code: "600519"},
		}}},
		[]domain.Watchlist{{ID: "w1", Name: "候选池"}},
		[]domain.AlertRule{{ID: "a1", Name: "止损 -15%"}},
	).buildIndex(context.Background(), "u1")

	if len(idx.Books) != 1 || idx.Books[0].ID != "p1" || idx.Books[0].Name != "主组合" {
		t.Fatalf("books = %+v", idx.Books)
	}
	if len(idx.Books[0].Codes) != 2 {
		t.Fatalf("codes = %+v", idx.Books[0].Codes)
	}
	if len(idx.Watchlists) != 1 || idx.Watchlists[0] != "候选池" {
		t.Fatalf("watchlists = %+v", idx.Watchlists)
	}
	if len(idx.AlertRules) != 1 || idx.AlertRules[0] != "止损 -15%" {
		t.Fatalf("rules = %+v", idx.AlertRules)
	}
}

// 归档的账按定义就是没人在维护的，不接受新写入。放进索引等于邀请模型往里写。
func TestBuildIndexLeavesArchivedBooksOut(t *testing.T) {
	at := assistantArchivedAt()
	idx := indexService([]domain.Portfolio{
		{ID: "live", Name: "在用"},
		{ID: "done", Name: "退役", ArchivedAt: &at},
	}, nil, nil).buildIndex(context.Background(), "u1")

	if len(idx.Books) != 1 || idx.Books[0].ID != "live" {
		t.Fatalf("books = %+v", idx.Books)
	}
}

// 截断了就要说，否则模型会以为它看到的是全部。
func TestBuildIndexCapsTheCodesAndSaysSo(t *testing.T) {
	holdings := make([]domain.Holding, assistantIndexCodeCap+50)
	for i := range holdings {
		holdings[i] = domain.Holding{Code: string(rune('a'+i%26)) + "00000"}
	}
	idx := indexService([]domain.Portfolio{{ID: "p1", Name: "大账", Holdings: holdings}}, nil, nil).
		buildIndex(context.Background(), "u1")

	total := 0
	for _, b := range idx.Books {
		total += len(b.Codes)
	}
	if total > assistantIndexCodeCap {
		t.Fatalf("codes = %d, want at most %d", total, assistantIndexCodeCap)
	}
	if !idx.Truncated {
		t.Fatal("the index was truncated without saying so")
	}
}

// 索引是背景不是答案：任何一段读不出来只是少一点背景，不该让这一轮失败。
func TestBuildIndexSurvivesAFailedRead(t *testing.T) {
	svc := NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{err: errors.New("db down")},
		Watchlists: stubAssistantWatchlists{err: errors.New("db down")},
		Alerts:     stubAssistantAlerts{err: errors.New("db down")},
	})
	idx := svc.buildIndex(context.Background(), "u1")
	if len(idx.Books) != 0 || len(idx.Watchlists) != 0 {
		t.Fatalf("index = %+v", idx)
	}
}

func TestBuildIndexWithNoPortsWired(t *testing.T) {
	idx := NewAssistantService(AssistantServiceArgs{}).buildIndex(context.Background(), "u1")
	if len(idx.Books) != 0 {
		t.Fatalf("index = %+v", idx)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `cd /Users/ws.qiu/GolandProjects/personal/market/backend && $HOME/sdk/go1.24.3/bin/go test -count=1 -run TestBuildIndex ./internal/application/`
Expected: FAIL，`undefined: NewAssistantService`

- [ ] **Step 3: 写服务骨架**

创建 `backend/internal/application/assistant_service.go`：

```go
package application

// AssistantServiceArgs wires the assistant. Every port is optional: a service
// missing one degrades that capability rather than refusing to start.
type AssistantServiceArgs struct {
	Portfolios AssistantPortfolios
	Watchlists AssistantWatchlists
	Alerts     AssistantAlerts
}

// AssistantService turns a message into proposals, and applies the ones the user
// confirms. It owns no write path of its own — see assistant_apply.go.
type AssistantService struct {
	portfolios AssistantPortfolios
	watchlists AssistantWatchlists
	alerts     AssistantAlerts
}

func NewAssistantService(args AssistantServiceArgs) *AssistantService {
	return &AssistantService{
		portfolios: args.Portfolios,
		watchlists: args.Watchlists,
		alerts:     args.Alerts,
	}
}
```

- [ ] **Step 4: 写索引实现**

创建 `backend/internal/application/assistant_index.go`：

```go
package application

import (
	"context"
	"log"

	"market-backend/internal/domain"
)

// assistantIndexCodeCap bounds how many holding codes reach the model.
//
// The index is background, not the answer: it exists so the router can resolve
// 「主组合」 to an id and 「茅台」 to a code. Ten books of fifty positions would
// spend real tokens on a list nobody reads to the end, so it stops — and says so,
// because a truncated list that looks complete is worse than a short one.
const assistantIndexCodeCap = 200

// AssistantPortfolios lists the account's books (repository.PortfolioRepository).
type AssistantPortfolios interface {
	List(ctx context.Context, userID string) ([]domain.Portfolio, error)
}

// AssistantWatchlists lists the account's watchlists (WatchlistService).
type AssistantWatchlists interface {
	List(ctx context.Context, userID string) ([]domain.Watchlist, error)
}

// AssistantAlerts lists the account's rules (AlertService). "" = every book.
type AssistantAlerts interface {
	ListRules(ctx context.Context, userID, portfolioID string) ([]domain.AlertRule, error)
}

// AssistantBook is one book as the model sees it: enough to name it and to know
// what it holds, and nothing else.
type AssistantBook struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Codes []string `json:"codes,omitempty"`
}

// AssistantIndex is the entire context a turn hands to the model.
//
// Names and ids, not figures. The router needs to resolve 「加进主组合」 to an id;
// it does not need amounts, and sending them would spend tokens on numbers the
// proposal is going to be validated against anyway.
type AssistantIndex struct {
	Books      []AssistantBook `json:"books"`
	Watchlists []string        `json:"watchlists,omitempty"`
	AlertRules []string        `json:"alert_rules,omitempty"`
	// Truncated says the code lists stop short of the truth.
	Truncated bool `json:"truncated,omitempty"`
}

// buildIndex assembles the context for one turn, scoped to one account.
//
// Every read is best-effort: the index is background, so a section that cannot be
// read costs the model some context rather than costing the user their turn.
func (s *AssistantService) buildIndex(ctx context.Context, userID string) AssistantIndex {
	index := AssistantIndex{Books: []AssistantBook{}}

	if s.portfolios != nil {
		books, err := s.portfolios.List(ctx, userID)
		if err != nil {
			log.Printf("assistant index: books for %s: %v", userID, err)
		}
		codes := 0
		for _, book := range books {
			// An archived book is not being maintained, so it takes no new writes —
			// and listing it would invite the model to propose one.
			if book.Archived() {
				continue
			}
			entry := AssistantBook{ID: book.ID, Name: book.Name}
			for _, h := range book.Holdings {
				if codes >= assistantIndexCodeCap {
					index.Truncated = true
					break
				}
				if code := domain.NormalizeCode(h.Code); code != "" {
					entry.Codes = append(entry.Codes, code)
					codes++
				}
			}
			index.Books = append(index.Books, entry)
		}
	}

	if s.watchlists != nil {
		lists, err := s.watchlists.List(ctx, userID)
		if err != nil {
			log.Printf("assistant index: watchlists for %s: %v", userID, err)
		}
		for _, list := range lists {
			index.Watchlists = append(index.Watchlists, list.Name)
		}
	}

	if s.alerts != nil {
		rules, err := s.alerts.ListRules(ctx, userID, "")
		if err != nil {
			log.Printf("assistant index: alert rules for %s: %v", userID, err)
		}
		for _, rule := range rules {
			index.AlertRules = append(index.AlertRules, rule.Name)
		}
	}
	return index
}
```

- [ ] **Step 5: 跑测试确认通过**

Run: `cd /Users/ws.qiu/GolandProjects/personal/market/backend && gofmt -w . && $HOME/sdk/go1.24.3/bin/go test -count=1 -run TestBuildIndex ./internal/application/`
Expected: PASS（5 个用例）

- [ ] **Step 6: 全包回归 + 提交**

Run: `cd /Users/ws.qiu/GolandProjects/personal/market/backend && test -z "$(gofmt -l .)" && $HOME/sdk/go1.24.3/bin/go vet ./... && $HOME/sdk/go1.24.3/bin/go test -count=1 -p 2 ./... 2>&1 | grep -E "^(FAIL|---)"`
Expected: 无输出

```bash
git add backend/internal/application/assistant_index.go backend/internal/application/assistant_service.go backend/internal/application/assistant_index_test.go
git commit -m "feat(assistant): the compact account index a turn hands to the model

Names and ids, not figures: the router needs to resolve 「加进主组合」 to an id and
「茅台」 to a code. Amounts would spend tokens on numbers the proposal gets validated
against anyway, and the index is built server-side from the session's own account, so
one account's context can never reach another's turn.

Archived books are left out. One is by definition not being maintained, so it takes no
new writes — and listing it would invite the model to propose one.

The code list stops at a cap and says when it did, because a truncated list that looks
complete is worse than a short one. Every read is best-effort: this is background, so a
section that fails costs the model some context rather than costing the user their turn."
```

---

### Task 3: 意图路由

一次**纯文本**调用（不是多模态），只被告知「有没有带图」。

**这个 task 的测试测的是解析与兜底，不是模型的分类准确率**——后者没法单测。fixture 表的价值在于：模型回了个没见过的意图、回了个不存在的账本 id、回了段不是 JSON 的东西时，这一层各自做什么。

**Files:**
- Create: `backend/internal/application/assistant_route.go`
- Create: `backend/internal/infrastructure/ai/assistant_router.go`
- Test: `backend/internal/infrastructure/ai/assistant_router_test.go`

**Interfaces:**
- Consumes: `ai.TextGenerator`（`GenerateText(ctx, systemPrompt, userPrompt string, config domain.AIConfig) (string, error)`）、`ai.extractJSONPayload`、`application.AssistantIndex`
- Produces:
  - `application.AssistantIntent` 及 `IntentAsk` / `IntentImportHoldings` / `IntentAddTrade` / `IntentPatchHoldings` / `IntentWatchlistAdd` / `IntentCreateAlert` / `IntentUnknown`
  - `application.AssistantTurnMessage struct { Role, Content string }`
  - `application.AssistantRouteRequest struct { Message string; HasImage bool; CurrentPortfolioID string; Index AssistantIndex; History []AssistantTurnMessage }`
  - `application.AssistantRoute struct { Intent AssistantIntent; PortfolioID string; Reply string }`
  - `application.AssistantRouterPort interface { Route(ctx context.Context, req AssistantRouteRequest, config domain.AIConfig) (AssistantRoute, error) }`
  - `func ai.NewAssistantRouter() ai.AssistantRouter`、`func ai.NewAssistantRouterWithGenerator(g TextGenerator) ai.AssistantRouter`

- [ ] **Step 1: 写失败的测试**

创建 `backend/internal/infrastructure/ai/assistant_router_test.go`：

```go
package ai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeRouterGenerator struct {
	reply        string
	err          error
	gotSystem    string
	gotUser      string
	calls        int
}

func (f *fakeRouterGenerator) GenerateText(_ context.Context, systemPrompt, userPrompt string, _ domain.AIConfig) (string, error) {
	f.calls++
	f.gotSystem, f.gotUser = systemPrompt, userPrompt
	return f.reply, f.err
}

func routeRequest() application.AssistantRouteRequest {
	return application.AssistantRouteRequest{
		Message:            "昨天买了 1000 块 110022",
		CurrentPortfolioID: "p1",
		Index: application.AssistantIndex{Books: []application.AssistantBook{
			{ID: "p1", Name: "主组合", Codes: []string{"110022"}},
			{ID: "p2", Name: "卫星组合"},
		}},
	}
}

func TestRouteParsesTheIntentAndTheBook(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"intent":"add_trade","portfolio_id":"p2"}`}
	got, err := NewAssistantRouterWithGenerator(gen).Route(context.Background(), routeRequest(), domain.AIConfig{})
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if got.Intent != application.IntentAddTrade || got.PortfolioID != "p2" {
		t.Fatalf("route = %+v", got)
	}
}

// 模型编了一个不存在的账本 id 就等于在指一本别人的账。清掉，让前端出选择器。
func TestRouteClearsABookIDTheIndexDoesNotContain(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"intent":"add_trade","portfolio_id":"p-made-up"}`}
	got, _ := NewAssistantRouterWithGenerator(gen).Route(context.Background(), routeRequest(), domain.AIConfig{})
	if got.PortfolioID != "" {
		t.Fatalf("portfolio id = %q, want it cleared", got.PortfolioID)
	}
}

// 没见过的意图一律降级成 unknown，绝不放一个编出来的意图往下走。
func TestRouteMapsAnUnknownIntentToUnknown(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"intent":"delete_everything"}`}
	got, _ := NewAssistantRouterWithGenerator(gen).Route(context.Background(), routeRequest(), domain.AIConfig{})
	if got.Intent != application.IntentUnknown {
		t.Fatalf("intent = %q", got.Intent)
	}
}

// 「没读懂」和「AI 没连上」必须是两个可区分的失败，否则 provider 宕机看起来像用户
// 表达不清。这里只保证解析失败会报错；分辨两者是 Task 8 的事。
func TestRouteFailsOnUnparseableOutput(t *testing.T) {
	gen := &fakeRouterGenerator{reply: "我觉得你想记一笔流水"}
	if _, err := NewAssistantRouterWithGenerator(gen).Route(context.Background(), routeRequest(), domain.AIConfig{}); err == nil {
		t.Fatal("expected an error for output that is not JSON")
	}
}

func TestRoutePropagatesAGeneratorFailure(t *testing.T) {
	gen := &fakeRouterGenerator{err: errors.New("upstream down")}
	if _, err := NewAssistantRouterWithGenerator(gen).Route(context.Background(), routeRequest(), domain.AIConfig{}); err == nil {
		t.Fatal("expected the generator error to propagate")
	}
}

// 带图而文字没给线索时默认按持仓截图走——远比交易记录常见，而且猜错只损失一次识别。
func TestRouteDefaultsAnImageToImportWhenTheTextSaysNothing(t *testing.T) {
	req := routeRequest()
	req.Message = ""
	req.HasImage = true
	gen := &fakeRouterGenerator{reply: `{"intent":"unknown"}`}

	got, _ := NewAssistantRouterWithGenerator(gen).Route(context.Background(), req, domain.AIConfig{})
	if got.Intent != application.IntentImportHoldings {
		t.Fatalf("intent = %q, want import_holdings", got.Intent)
	}
}

// 没带图时 unknown 就是 unknown，不许升级成导入。
func TestRouteKeepsUnknownWithoutAnImage(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"intent":"unknown","reply":"没读懂"}`}
	got, _ := NewAssistantRouterWithGenerator(gen).Route(context.Background(), routeRequest(), domain.AIConfig{})
	if got.Intent != application.IntentUnknown || got.Reply != "没读懂" {
		t.Fatalf("route = %+v", got)
	}
}

// 路由必须看得到索引（否则解析不出「主组合」）和消息本身，且必须被告知有没有图。
func TestRoutePromptCarriesTheIndexTheMessageAndTheImageFlag(t *testing.T) {
	req := routeRequest()
	req.HasImage = true
	gen := &fakeRouterGenerator{reply: `{"intent":"import_holdings"}`}

	if _, err := NewAssistantRouterWithGenerator(gen).Route(context.Background(), req, domain.AIConfig{}); err != nil {
		t.Fatalf("Route: %v", err)
	}
	for _, want := range []string{"主组合", "p1", "昨天买了 1000 块 110022", "有一张图片"} {
		if !strings.Contains(gen.gotUser, want) {
			t.Fatalf("prompt is missing %q:\n%s", want, gen.gotUser)
		}
	}
	// 一次调用，且是纯文本的——图片字节不进路由，路由要保持便宜。
	if gen.calls != 1 {
		t.Fatalf("calls = %d", gen.calls)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `cd /Users/ws.qiu/GolandProjects/personal/market/backend && $HOME/sdk/go1.24.3/bin/go test -count=1 -run TestRoute ./internal/infrastructure/ai/`
Expected: FAIL，`undefined: NewAssistantRouterWithGenerator`

- [ ] **Step 3: 写 application 侧的类型与端口**

创建 `backend/internal/application/assistant_route.go`：

```go
package application

import (
	"context"

	"market-backend/internal/domain"
)

// AssistantIntent is what one turn is asking for.
type AssistantIntent string

const (
	IntentAsk              AssistantIntent = "ask"
	IntentImportHoldings   AssistantIntent = "import_holdings"
	IntentAddTrade         AssistantIntent = "add_trade"
	IntentPatchHoldings    AssistantIntent = "patch_holdings"
	IntentWatchlistAdd     AssistantIntent = "watchlist_add"
	IntentCreateAlert      AssistantIntent = "create_alert"
	// IntentUnknown is a legitimate answer. A router that guesses rather than
	// admitting it cannot tell produces a card the user has to notice is wrong.
	IntentUnknown AssistantIntent = "unknown"
)

// Valid reports whether an intent is one this build handles. Anything else is
// downgraded to IntentUnknown rather than carried forward.
func (i AssistantIntent) Valid() bool {
	switch i {
	case IntentAsk, IntentImportHoldings, IntentAddTrade, IntentPatchHoldings,
		IntentWatchlistAdd, IntentCreateAlert, IntentUnknown:
		return true
	}
	return false
}

// AssistantTurnMessage is one prior exchange, as the client kept it.
type AssistantTurnMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// AssistantRouteRequest is what the router sees.
//
// HasImage rather than the image itself: routing stays a cheap text call, so the
// router is told an image is attached and never reads its bytes.
type AssistantRouteRequest struct {
	Message            string
	HasImage           bool
	CurrentPortfolioID string
	Index              AssistantIndex
	History            []AssistantTurnMessage
}

// AssistantRoute is the router's answer.
type AssistantRoute struct {
	Intent AssistantIntent
	// PortfolioID is empty when the router could not tell which book. The UI asks;
	// a guess here would write money into the wrong account.
	PortfolioID string
	// Reply is what to say to the user when there is nothing to propose.
	Reply string
}

// AssistantRouterPort classifies one turn (ai.AssistantRouter).
type AssistantRouterPort interface {
	Route(ctx context.Context, req AssistantRouteRequest, config domain.AIConfig) (AssistantRoute, error)
}
```

- [ ] **Step 4: 写 ai 侧的实现**

创建 `backend/internal/infrastructure/ai/assistant_router.go`：

```go
package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

// AssistantRouter decides what one chat turn is asking for.
//
// A text-only call on purpose: it is told whether an image is attached but never
// reads its bytes, which keeps routing cheap enough to run on every message.
type AssistantRouter struct {
	generator TextGenerator
}

func NewAssistantRouter() AssistantRouter {
	return NewAssistantRouterWithGenerator(NewAnalyzerDispatcher())
}

func NewAssistantRouterWithGenerator(generator TextGenerator) AssistantRouter {
	return AssistantRouter{generator: generator}
}

const assistantRouterSystemPrompt = `你是一个意图分类器。只输出 JSON 对象，不输出 Markdown、解释或代码块。
你不执行任何操作，也不编造用户没有提供的信息。`

// routerReply is the shape the model must answer in.
type routerReply struct {
	Intent      string `json:"intent"`
	PortfolioID string `json:"portfolio_id"`
	Reply       string `json:"reply"`
}

func buildRouterUserPrompt(req application.AssistantRouteRequest) (string, error) {
	index, err := json.MarshalIndent(req.Index, "", "  ")
	if err != nil {
		return "", fmt.Errorf("serialize assistant index: %w", err)
	}
	var b strings.Builder
	b.WriteString(`判断用户这句话想做哪一件事。

输出格式：{"intent": "", "portfolio_id": "", "reply": ""}

intent 只能是以下之一：
- ask：在问问题，不要求改任何数据
- import_holdings：想从截图导入持仓
- add_trade：想记一笔买入/卖出/分红
- patch_holdings：想改某个持仓的金额或成本、删掉某一行、或改现金
- watchlist_add：想把标的加进观察名单
- create_alert：想建一条价格或收益的提醒
- unknown：以上都不像，或者信息不足以判断

规则：
1. portfolio_id 只能填下面「账户索引」里出现过的 id。**判断不出是哪本账就留空字符串**——留空会让界面问用户，而填错会把钱记到别的账上；
2. reply 只在 intent 为 unknown 时填，用一句中文说明还缺什么信息；其余情况留空；
3. 不要输出任何金额、代码或日期——那是下一步的事，你只负责分类；
4. 分不出来就回 unknown。硬猜一个意图会让用户看到一张莫名其妙的卡片。

`)
	if req.HasImage {
		b.WriteString("这一轮**有一张图片**。持仓列表截图对应 import_holdings；交易确认单截图对应 add_trade。\n\n")
	}
	if req.CurrentPortfolioID != "" {
		fmt.Fprintf(&b, "用户当前正在看的账本 id：%s\n\n", req.CurrentPortfolioID)
	}
	for _, turn := range req.History {
		fmt.Fprintf(&b, "%s：%s\n", turn.Role, turn.Content)
	}
	fmt.Fprintf(&b, "\n账户索引：\n%s\n\n用户这句话：\n%s\n", index, req.Message)
	return b.String(), nil
}

// Route classifies one turn.
func (r AssistantRouter) Route(
	ctx context.Context, req application.AssistantRouteRequest, config domain.AIConfig,
) (application.AssistantRoute, error) {
	userPrompt, err := buildRouterUserPrompt(req)
	if err != nil {
		return application.AssistantRoute{}, err
	}
	text, err := r.generator.GenerateText(ctx, assistantRouterSystemPrompt, userPrompt, config)
	if err != nil {
		return application.AssistantRoute{}, err
	}
	var reply routerReply
	if err := json.Unmarshal([]byte(extractJSONPayload(text)), &reply); err != nil {
		return application.AssistantRoute{}, fmt.Errorf("parse assistant route JSON: %w", err)
	}

	intent := application.AssistantIntent(strings.TrimSpace(reply.Intent))
	if !intent.Valid() {
		// Never carry an invented intent forward.
		intent = application.IntentUnknown
	}
	// An image with no textual clue is a holdings screenshot far more often than
	// anything else, and guessing wrong costs one recognition rather than a wrong
	// write. The card says which reading it took.
	if intent == application.IntentUnknown && req.HasImage {
		intent = application.IntentImportHoldings
	}

	route := application.AssistantRoute{Intent: intent, Reply: strings.TrimSpace(reply.Reply)}
	if id := strings.TrimSpace(reply.PortfolioID); id != "" && knownBook(req.Index, id) {
		route.PortfolioID = id
	}
	return route, nil
}

// knownBook reports whether an id is one the index actually offered. A model that
// invents one is pointing at a book that is not there — or worse, at somebody
// else's — so it is dropped and the UI asks instead.
func knownBook(index application.AssistantIndex, id string) bool {
	for _, book := range index.Books {
		if book.ID == id {
			return true
		}
	}
	return false
}
```

如果 `NewAnalyzerDispatcher` 这个构造名在仓库里不存在，用 `NewVerdictStructurer()` 里那一行同样位置的构造函数（`grep -n "func NewVerdictStructurer" -A 3 internal/infrastructure/ai/verdict_structurer.go`），保持与既有 structurer 一致。

- [ ] **Step 5: 跑测试确认通过**

Run: `cd /Users/ws.qiu/GolandProjects/personal/market/backend && gofmt -w . && $HOME/sdk/go1.24.3/bin/go test -count=1 -run TestRoute ./internal/infrastructure/ai/`
Expected: PASS（8 个用例）

- [ ] **Step 6: 全包回归 + 提交**

Run: `cd /Users/ws.qiu/GolandProjects/personal/market/backend && test -z "$(gofmt -l .)" && $HOME/sdk/go1.24.3/bin/go vet ./... && $HOME/sdk/go1.24.3/bin/go test -count=1 -p 2 ./... 2>&1 | grep -E "^(FAIL|---)"`
Expected: 无输出

```bash
git add backend/internal/application/assistant_route.go backend/internal/infrastructure/ai/assistant_router.go backend/internal/infrastructure/ai/assistant_router_test.go
git commit -m "feat(assistant): route one turn to an intent, cheaply

A text-only call: the router is told an image is attached and never reads its bytes,
which keeps classification cheap enough to run on every message. The narrow prompts
that make this app's extraction accurate stay narrow because each intent keeps its own.

Three refusals, because a router that guesses costs the user a card they have to
notice is wrong. An intent this build does not know becomes unknown rather than being
carried forward. A portfolio id the index never offered is dropped — a model inventing
one is pointing at a book that is not there — and the UI asks instead. Output that is
not JSON is an error, so the service can tell 没读懂 apart from AI 没连上.

An image with no textual clue defaults to a holdings screenshot: far more common than
the alternative, and guessing wrong costs one recognition rather than a wrong write.
The card states which reading it took."
```

---

### Task 4: 四个窄抽取器

一个文件、四个函数，共用 system prompt 与解析辅助。每个 prompt 只讲一件事——这是这个 app 抽取准确率的来源，别合并。

**关键细节**：`Today` 由服务端按交易所时区给，模型不许自己猜今天几号，否则「昨天」会解析错。

**Files:**
- Create: `backend/internal/infrastructure/ai/assistant_structurers.go`
- Modify: `backend/internal/application/assistant_route.go`（追加 `AssistantExtractRequest` 与 `AssistantExtractors`）
- Test: `backend/internal/infrastructure/ai/assistant_structurers_test.go`

**Interfaces:**
- Consumes: `ai.TextGenerator`、`ai.extractJSONPayload`、`domain.TradeProposal`、`domain.HoldingsProposal`、`domain.WatchlistProposal`、`domain.AlertProposal`、`domain.AlertRule`、`domain.WatchlistItem`
- Produces:
  - `application.AssistantExtractRequest struct { Message string; Book domain.Portfolio; Index AssistantIndex; History []AssistantTurnMessage; Today string }`
  - `application.AssistantExtractors interface { Trade(...); Holdings(...); Watchlist(...); Alert(...) }`（四个方法签名见下）
  - `func ai.NewAssistantExtractors() ai.AssistantExtractors`、`func ai.NewAssistantExtractorsWithGenerator(g TextGenerator) ai.AssistantExtractors`

- [ ] **Step 1: 写失败的测试**

创建 `backend/internal/infrastructure/ai/assistant_structurers_test.go`：

```go
package ai

import (
	"context"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

func extractRequest(message string) application.AssistantExtractRequest {
	return application.AssistantExtractRequest{
		Message: message,
		Today:   "2026-08-20",
		Book: domain.Portfolio{ID: "p1", Name: "主组合", CashAmount: 500, Holdings: []domain.Holding{
			{Code: "110022", Name: "易方达消费", Amount: 10000, CostAmount: 9000},
		}},
		Index: application.AssistantIndex{Books: []application.AssistantBook{
			{ID: "p1", Name: "主组合", Codes: []string{"110022"}},
		}},
	}
}

func TestTradeExtractorReadsTheFields(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"code":"110022","name":"易方达消费","side":"buy","trade_date":"2026-08-19","amount":1000,"shares":500,"fee":1.5,"note":"定投"}`}
	got, err := NewAssistantExtractorsWithGenerator(gen).
		Trade(context.Background(), extractRequest("昨天买了 1000 块 110022，500 份，手续费 1.5"), domain.AIConfig{})
	if err != nil {
		t.Fatalf("Trade: %v", err)
	}
	if got.Code != "110022" || got.Side != domain.TradeSideBuy || got.Amount != 1000 {
		t.Fatalf("trade = %+v", got)
	}
	if got.Shares == nil || *got.Shares != 500 {
		t.Fatalf("shares = %v", got.Shares)
	}
}

// 份额没说就是「未记录」，不是 0——流水的摊销把 0 和未知当两件事。
func TestTradeExtractorLeavesAnAbsentShareCountNil(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"code":"110022","side":"buy","trade_date":"2026-08-19","amount":1000}`}
	got, _ := NewAssistantExtractorsWithGenerator(gen).
		Trade(context.Background(), extractRequest("昨天买了 1000 块 110022"), domain.AIConfig{})
	if got.Shares != nil {
		t.Fatalf("shares = %v, want nil", *got.Shares)
	}
}

// 模型不许自己猜今天几号，否则「昨天」会解析到别的日子上去。
func TestTradeExtractorPromptCarriesTodayAndTheMessage(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"code":"110022","side":"buy","trade_date":"2026-08-19","amount":1000}`}
	if _, err := NewAssistantExtractorsWithGenerator(gen).
		Trade(context.Background(), extractRequest("昨天买了 1000 块 110022"), domain.AIConfig{}); err != nil {
		t.Fatalf("Trade: %v", err)
	}
	for _, want := range []string{"2026-08-20", "昨天买了 1000 块 110022"} {
		if !strings.Contains(gen.gotUser, want) {
			t.Fatalf("prompt is missing %q:\n%s", want, gen.gotUser)
		}
	}
}

func TestTradeExtractorFailsOnUnparseableOutput(t *testing.T) {
	gen := &fakeRouterGenerator{reply: "买入 110022 一千块"}
	if _, err := NewAssistantExtractorsWithGenerator(gen).
		Trade(context.Background(), extractRequest("x"), domain.AIConfig{}); err == nil {
		t.Fatal("expected an error for output that is not JSON")
	}
}

func TestHoldingsExtractorReadsAPatch(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"patches":[{"code":"110022","amount":11000}]}`}
	got, err := NewAssistantExtractorsWithGenerator(gen).
		Holdings(context.Background(), extractRequest("把 110022 改成 11000"), domain.AIConfig{})
	if err != nil {
		t.Fatalf("Holdings: %v", err)
	}
	if len(got.Patches) != 1 || got.Patches[0].Amount == nil || *got.Patches[0].Amount != 11000 {
		t.Fatalf("patches = %+v", got.Patches)
	}
	// 没提到成本就不许动它。
	if got.Patches[0].CostAmount != nil {
		t.Fatalf("cost was set without being asked: %v", *got.Patches[0].CostAmount)
	}
}

// 改持仓要看得见这本账现在有什么，否则模型无从判断改的是哪一行。
func TestHoldingsExtractorPromptCarriesTheBooksRows(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"patches":[]}`}
	if _, err := NewAssistantExtractorsWithGenerator(gen).
		Holdings(context.Background(), extractRequest("改一下"), domain.AIConfig{}); err != nil {
		t.Fatalf("Holdings: %v", err)
	}
	for _, want := range []string{"110022", "10000"} {
		if !strings.Contains(gen.gotUser, want) {
			t.Fatalf("prompt is missing %q:\n%s", want, gen.gotUser)
		}
	}
}

func TestHoldingsExtractorReadsARemoval(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"patches":[{"code":"110022","remove":true}]}`}
	got, _ := NewAssistantExtractorsWithGenerator(gen).
		Holdings(context.Background(), extractRequest("把 110022 删掉"), domain.AIConfig{})
	if len(got.Patches) != 1 || !got.Patches[0].Remove {
		t.Fatalf("patches = %+v", got.Patches)
	}
}

func TestWatchlistExtractorReadsTheItems(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"name":"候选池","items":[{"code":"600519","note":"等回调"}]}`}
	got, err := NewAssistantExtractorsWithGenerator(gen).
		Watchlist(context.Background(), extractRequest("把茅台加进候选池，等回调"), domain.AIConfig{})
	if err != nil {
		t.Fatalf("Watchlist: %v", err)
	}
	if got.Name != "候选池" || len(got.Items) != 1 || got.Items[0].Code != "600519" {
		t.Fatalf("watchlist = %+v", got)
	}
}

func TestAlertExtractorReadsTheRule(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"name":"茅台跌破 1600","metric":"holding_price_abs","comparator":"lt","threshold":1600,"code":"600519","severity":"warning"}`}
	got, err := NewAssistantExtractorsWithGenerator(gen).
		Alert(context.Background(), extractRequest("茅台跌破 1600 提醒我"), domain.AIConfig{})
	if err != nil {
		t.Fatalf("Alert: %v", err)
	}
	if got.Rule.Name != "茅台跌破 1600" || got.Rule.Metric != domain.MetricHoldingPriceAbs {
		t.Fatalf("rule = %+v", got.Rule)
	}
	if got.Rule.Comparator != domain.ComparatorLT || got.Rule.Threshold != 1600 {
		t.Fatalf("rule = %+v", got.Rule)
	}
}

// 告警的可选指标是一份固定清单，prompt 必须把它列出来，否则模型会编一个指标名，
// 而 ValidateAlertRule 只会给出一句「未知指标」，用户看不出该怎么改。
func TestAlertExtractorPromptListsTheMetrics(t *testing.T) {
	gen := &fakeRouterGenerator{reply: `{"name":"x","metric":"holding_price_abs","comparator":"lt","threshold":1}`}
	if _, err := NewAssistantExtractorsWithGenerator(gen).
		Alert(context.Background(), extractRequest("x"), domain.AIConfig{}); err != nil {
		t.Fatalf("Alert: %v", err)
	}
	for _, want := range []string{"holding_price_abs", "holding_gain_pct", "portfolio_drawdown_pct"} {
		if !strings.Contains(gen.gotUser, want) {
			t.Fatalf("prompt does not list %q:\n%s", want, gen.gotUser)
		}
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `cd /Users/ws.qiu/GolandProjects/personal/market/backend && $HOME/sdk/go1.24.3/bin/go test -count=1 -run 'TestTradeExtractor|TestHoldingsExtractor|TestWatchlistExtractor|TestAlertExtractor' ./internal/infrastructure/ai/`
Expected: FAIL，`undefined: NewAssistantExtractorsWithGenerator`

- [ ] **Step 3: 在 application 追加端口**

在 `backend/internal/application/assistant_route.go` 末尾追加：

```go
// AssistantExtractRequest is what a narrow extractor sees.
//
// Today comes from the server in market time. A model asked to resolve 「昨天」
// against its own idea of the date lands on the wrong day, and a trade dated wrong
// amortizes wrong.
type AssistantExtractRequest struct {
	Message string
	// Book is the target book, needed by the holdings extractor to know which rows
	// exist. Zero value for intents that do not touch holdings.
	Book    domain.Portfolio
	Index   AssistantIndex
	History []AssistantTurnMessage
	Today   string
}

// AssistantExtractors turns one classified turn into a payload
// (ai.AssistantExtractors). Each method keeps its own narrow prompt: merging them
// is what would cost the extraction accuracy this app relies on.
type AssistantExtractors interface {
	Trade(ctx context.Context, req AssistantExtractRequest, config domain.AIConfig) (domain.TradeProposal, error)
	Holdings(ctx context.Context, req AssistantExtractRequest, config domain.AIConfig) (domain.HoldingsProposal, error)
	Watchlist(ctx context.Context, req AssistantExtractRequest, config domain.AIConfig) (domain.WatchlistProposal, error)
	Alert(ctx context.Context, req AssistantExtractRequest, config domain.AIConfig) (domain.AlertProposal, error)
}
```

- [ ] **Step 4: 写四个抽取器**

创建 `backend/internal/infrastructure/ai/assistant_structurers.go`：

```go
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

// Trade reads one ledger row.
func (s AssistantExtractors) Trade(
	ctx context.Context, req application.AssistantExtractRequest, config domain.AIConfig,
) (domain.TradeProposal, error) {
	prompt := `从用户这句话里抽出一笔交易流水。

输出格式：{"code": "", "name": "", "side": "", "trade_date": "YYYY-MM-DD", "amount": 0, "shares": 0, "fee": 0, "note": ""}

字段要求：
1. side 只能是 buy（买入）、sell（卖出）、dividend（分红）三者之一；
2. amount 是这笔交易的金额，必须大于 0。买还是卖由 side 决定，不要用负数表示卖出；
3. **shares（份额）用户没说就整个省略这个字段**，不要填 0——流水里「没记份额」和「份额是 0」是两件不同的事；
4. fee 用户没说就省略；
5. trade_date 用 YYYY-MM-DD。用户说「昨天」就按上面给的今天往前推一天；完全没提日期就填今天；
6. code 用用户给的代码原文；用户只说了名字（如「茅台」）就把名字填进 name、code 留空。

` + promptHeader(req)

	var reply tradeReply
	if err := s.extractInto(ctx, prompt, config, &reply, "trade"); err != nil {
		return domain.TradeProposal{}, err
	}
	return domain.TradeProposal{
		Code: strings.TrimSpace(reply.Code), Name: strings.TrimSpace(reply.Name),
		Side: domain.TradeSide(strings.TrimSpace(reply.Side)), TradeDate: strings.TrimSpace(reply.TradeDate),
		Amount: reply.Amount, Shares: reply.Shares, Fee: reply.Fee, Note: strings.TrimSpace(reply.Note),
	}, nil
}

type holdingPatchReply struct {
	Code       string   `json:"code"`
	Remove     bool     `json:"remove"`
	Amount     *float64 `json:"amount"`
	CostAmount *float64 `json:"cost_amount"`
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

输出格式：{"patches": [{"code": "", "remove": false, "amount": 0, "cost_amount": 0}], "cash_amount": 0}

字段要求：
1. 只能改下面「这本账现有的持仓」里列出的代码，不要新增代码；
2. **用户没提到的字段整个省略**——省略表示「别动它」，填 0 表示「改成 0」，两者完全不同；
3. remove 为 true 表示删掉这一行，此时不要同时给 amount 或 cost_amount；
4. cash_amount 只在用户明确说了现金时才给；
5. 用户这句话没有要求改任何东西，就返回 {"patches": []}。

这本账现有的持仓：
` + rows.String() + fmt.Sprintf("现金：%.2f\n\n", req.Book.CashAmount) + promptHeader(req)

	var reply holdingsReply
	if err := s.extractInto(ctx, prompt, config, &reply, "holdings"); err != nil {
		return domain.HoldingsProposal{}, err
	}
	out := domain.HoldingsProposal{Patches: []domain.HoldingPatch{}, CashAmount: reply.CashAmount}
	for _, patch := range reply.Patches {
		out.Patches = append(out.Patches, domain.HoldingPatch{
			Code: strings.TrimSpace(patch.Code), Remove: patch.Remove,
			Amount: patch.Amount, CostAmount: patch.CostAmount,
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
- industry_top_weight_pct：穿透基金后单一行业占整本账的比例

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
```

- [ ] **Step 5: 跑测试确认通过**

Run: `cd /Users/ws.qiu/GolandProjects/personal/market/backend && gofmt -w . && $HOME/sdk/go1.24.3/bin/go test -count=1 -run 'Extractor' ./internal/infrastructure/ai/`
Expected: PASS（10 个用例）

- [ ] **Step 6: 全包回归 + 提交**

Run: `cd /Users/ws.qiu/GolandProjects/personal/market/backend && test -z "$(gofmt -l .)" && $HOME/sdk/go1.24.3/bin/go vet ./... && $HOME/sdk/go1.24.3/bin/go test -count=1 -p 2 ./... 2>&1 | grep -E "^(FAIL|---)"`
Expected: 无输出

```bash
git add backend/internal/infrastructure/ai/assistant_structurers.go backend/internal/infrastructure/ai/assistant_structurers_test.go backend/internal/application/assistant_route.go
git commit -m "feat(assistant): four narrow extractors, one per intent

One prompt per intent, each saying one thing. This app's extraction accuracy comes
from prompts that stay narrow — a single prompt carrying five schemas would trade
that away to save one call.

Two distinctions the prompts are explicit about, because getting either wrong is a
wrong number rather than a wrong word. An absent share count is omitted rather than
sent as 0: the ledger treats missing as unknown, and that is what decides whether a
cost can be amortized at all. An omitted holdings field means leave it alone while 0
means change it to zero, so the schema uses pointers and the prompt says so.

Today's date comes from the server in market time. A model resolving 「昨天」 against
its own idea of the date lands on the wrong day, and a trade dated wrong amortizes
wrong.

The alert prompt spells out the metric list, because ValidateAlertRule can only
answer 「未知指标」 to an invented one — which tells the reader nothing about how to
fix it."
```

---

### Task 5: `Turn` 编排（纯文本）

把路由结果分派到抽取器，校验，返回。**图片链路在 Task 11**，这个 task 只处理文字。

**失败分类是这个 task 的核心**：provider 挂了要 return error（handler 转 502），模型输出解析不出来要 return 一个带 Reply 的正常结果（200，对话继续）。两者混成一句会让 provider 宕机看起来像用户表达不清。

**Files:**
- Modify: `backend/internal/application/assistant_service.go`
- Test: `backend/internal/application/assistant_turn_test.go`

**Interfaces:**
- Consumes: `AssistantRouterPort`、`AssistantExtractors`、`AskCommand` / `AskResult`、`ConfigSource`（`GetAIConfig`）、`domain.ValidateProposal`、`domain.ProposalKind.Label()`
- Produces:
  - `type AssistantTurnCommand struct { Message string; CurrentPortfolioID string; History []AssistantTurnMessage }`
  - `type AssistantTurnResult struct { Reply string; Proposals []domain.Proposal; TaskID string }`
  - `type AssistantAsk interface { Ask(ctx context.Context, userID string, cmd AskCommand) (AskResult, error) }`
  - `func (s *AssistantService) Turn(ctx context.Context, userID string, cmd AssistantTurnCommand) (AssistantTurnResult, error)`
  - `AssistantServiceArgs` 追加 `Router`、`Extractors`、`Ask`、`Config`、`Now func() time.Time`

- [ ] **Step 1: 写失败的测试**

创建 `backend/internal/application/assistant_turn_test.go`：

```go
package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type stubRouter struct {
	route AssistantRoute
	err   error
	gotReq AssistantRouteRequest
}

func (s *stubRouter) Route(_ context.Context, req AssistantRouteRequest, _ domain.AIConfig) (AssistantRoute, error) {
	s.gotReq = req
	return s.route, s.err
}

type stubExtractors struct {
	trade     domain.TradeProposal
	holdings  domain.HoldingsProposal
	watchlist domain.WatchlistProposal
	alert     domain.AlertProposal
	err       error
	gotReq    AssistantExtractRequest
}

func (s *stubExtractors) Trade(_ context.Context, req AssistantExtractRequest, _ domain.AIConfig) (domain.TradeProposal, error) {
	s.gotReq = req
	return s.trade, s.err
}
func (s *stubExtractors) Holdings(_ context.Context, req AssistantExtractRequest, _ domain.AIConfig) (domain.HoldingsProposal, error) {
	s.gotReq = req
	return s.holdings, s.err
}
func (s *stubExtractors) Watchlist(_ context.Context, req AssistantExtractRequest, _ domain.AIConfig) (domain.WatchlistProposal, error) {
	s.gotReq = req
	return s.watchlist, s.err
}
func (s *stubExtractors) Alert(_ context.Context, req AssistantExtractRequest, _ domain.AIConfig) (domain.AlertProposal, error) {
	s.gotReq = req
	return s.alert, s.err
}

type stubAssistantAsk struct {
	result AskResult
	err    error
	gotCmd AskCommand
}

func (s *stubAssistantAsk) Ask(_ context.Context, _ string, cmd AskCommand) (AskResult, error) {
	s.gotCmd = cmd
	return s.result, s.err
}

// stubAssistantConfig satisfies whatever ConfigSource requires for GetAIConfig.
// Reuse the package's existing config fake if one is already present — grep for
// "GetAIConfig(ctx" in internal/application/*_test.go and prefer that over a new one.
type stubAssistantConfig struct{}

func (stubAssistantConfig) GetAIConfig(context.Context) (domain.AIConfig, error) {
	return domain.AIConfig{Provider: domain.AIProviderOpenAICompatible, APIKey: "k", ModelName: "m"}, nil
}

func turnService(router *stubRouter, ex *stubExtractors, ask *stubAssistantAsk, books []domain.Portfolio) *AssistantService {
	return NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: books},
		Router:     router,
		Extractors: ex,
		Ask:        ask,
		Config:     stubAssistantConfig{},
		Now:        func() time.Time { return time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC) },
	})
}

func mainBook() []domain.Portfolio {
	return []domain.Portfolio{{ID: "p1", Name: "主组合", Holdings: []domain.Holding{
		{Code: "110022", Name: "易方达消费", Amount: 10000, CostAmount: 9000},
	}}}
}

func TestTurnProducesATradeProposal(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade, PortfolioID: "p1"}}
	ex := &stubExtractors{trade: domain.TradeProposal{
		Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-19", Amount: 1000,
	}}
	got, err := turnService(router, ex, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "昨天买了 1000 块 110022"})
	if err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if len(got.Proposals) != 1 {
		t.Fatalf("proposals = %+v", got.Proposals)
	}
	p := got.Proposals[0]
	if p.Kind != domain.ProposalAddTrade || p.PortfolioID != "p1" || len(p.Problems) != 0 {
		t.Fatalf("proposal = %+v", p)
	}
	// 卡片要能一眼看出它理解成了什么。
	if !strings.Contains(p.Summary, domain.ProposalAddTrade.Label()) {
		t.Fatalf("summary = %q", p.Summary)
	}
}

// 校验在 turn 时就跑，好让卡片立刻显示问题——而不是等用户点了确认才说不行。
func TestTurnAttachesProblemsWithoutRefusingTheTurn(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade, PortfolioID: "p1"}}
	ex := &stubExtractors{trade: domain.TradeProposal{
		Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-19", Amount: 0,
	}}
	got, err := turnService(router, ex, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "买了 110022"})
	if err != nil {
		t.Fatalf("a proposal with problems must still come back: %v", err)
	}
	if len(got.Proposals) != 1 || len(got.Proposals[0].Problems) == 0 {
		t.Fatalf("proposals = %+v", got.Proposals)
	}
}

// 账本不明确时留空，让前端出选择器。模型猜错账本会把钱记到别人身上。
func TestTurnLeavesTheBookEmptyWhenTheRouterCouldNotTell(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade}}
	ex := &stubExtractors{trade: domain.TradeProposal{
		Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-19", Amount: 1000,
	}}
	got, _ := turnService(router, ex, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "买了 1000 块 110022"})
	if got.Proposals[0].PortfolioID != "" {
		t.Fatalf("portfolio id = %q, want it left for the UI to ask", got.Proposals[0].PortfolioID)
	}
}

// provider 挂了是 error（handler 转 502）；这和「没读懂」必须能分开。
func TestTurnReturnsAnErrorWhenTheProviderFails(t *testing.T) {
	router := &stubRouter{err: errors.New("upstream down")}
	if _, err := turnService(router, &stubExtractors{}, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "x"}); err == nil {
		t.Fatal("expected a provider failure to be an error")
	}
}

// 解析不出来是一次正常的回复：对话继续，只是没有提案。
func TestTurnRepliesRatherThanFailingWhenExtractionCannotBeParsed(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAddTrade, PortfolioID: "p1"}}
	ex := &stubExtractors{err: errors.New("parse assistant trade JSON: unexpected end of input")}
	got, err := turnService(router, ex, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "x"})
	if err != nil {
		t.Fatalf("an unparseable extraction must not fail the turn: %v", err)
	}
	if len(got.Proposals) != 0 || got.Reply == "" {
		t.Fatalf("result = %+v", got)
	}
}

func TestTurnRoutesAskToTheAskService(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAsk, PortfolioID: "p1"}}
	ask := &stubAssistantAsk{result: AskResult{Answer: "最危险的是 110022"}}
	got, err := turnService(router, &stubExtractors{}, ask, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "哪个持仓最危险"})
	if err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if got.Reply != "最危险的是 110022" || len(got.Proposals) != 0 {
		t.Fatalf("result = %+v", got)
	}
	if ask.gotCmd.PortfolioID != "p1" {
		t.Fatalf("ask went to book %q", ask.gotCmd.PortfolioID)
	}
}

// 问答仍是单本账的。说不出是哪本时要明说，而不是拿一本账去答。
func TestTurnAsksWhichBookBeforeAnswering(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentAsk}}
	ask := &stubAssistantAsk{}
	got, _ := turnService(router, &stubExtractors{}, ask, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "我一共交了多少手续费"})
	if ask.gotCmd.Question != "" {
		t.Fatal("answered without knowing which book")
	}
	if !strings.Contains(got.Reply, "哪本") {
		t.Fatalf("reply = %q", got.Reply)
	}
}

func TestTurnPassesTheRouterReplyThroughForUnknown(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentUnknown, Reply: "没说是哪只标的"}}
	got, _ := turnService(router, &stubExtractors{}, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "买了点"})
	if got.Reply != "没说是哪只标的" || len(got.Proposals) != 0 {
		t.Fatalf("result = %+v", got)
	}
}

// 抽取器要拿到今天的日期和目标账本的行，否则「昨天」和「改哪一行」都无从判断。
func TestTurnGivesTheExtractorTodayAndTheTargetBook(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentPatchHoldings, PortfolioID: "p1"}}
	ex := &stubExtractors{holdings: domain.HoldingsProposal{}}
	if _, err := turnService(router, ex, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "改一下"}); err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if ex.gotReq.Today != "2026-08-20" {
		t.Fatalf("today = %q", ex.gotReq.Today)
	}
	if len(ex.gotReq.Book.Holdings) != 1 || ex.gotReq.Book.Holdings[0].Code != "110022" {
		t.Fatalf("book = %+v", ex.gotReq.Book)
	}
}

// 路由要看得到索引和当前账本。
func TestTurnGivesTheRouterTheIndex(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentUnknown}}
	if _, err := turnService(router, &stubExtractors{}, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "x", CurrentPortfolioID: "p1"}); err != nil {
		t.Fatalf("Turn: %v", err)
	}
	if len(router.gotReq.Index.Books) != 1 || router.gotReq.CurrentPortfolioID != "p1" {
		t.Fatalf("route request = %+v", router.gotReq)
	}
}

func TestTurnRejectsAnEmptyMessage(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentUnknown}}
	if _, err := turnService(router, &stubExtractors{}, nil, mainBook()).
		Turn(context.Background(), "u1", AssistantTurnCommand{Message: "   "}); err == nil {
		t.Fatal("expected an empty message to be refused")
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `$HOME/sdk/go1.24.3/bin/go test -count=1 -run TestTurn ./internal/application/`
Expected: FAIL，`unknown field Router in struct literal`

- [ ] **Step 3: 重写 `assistant_service.go`**

替换整个 `backend/internal/application/assistant_service.go`：

```go
package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"market-backend/internal/domain"
)

// MaxAssistantMessageRunes bounds one message, for the same reason MaxAskQuestionRunes
// does: anything longer is a pasted document, and it would displace the index that
// makes the routing decision possible.
const MaxAssistantMessageRunes = 500

// MaxAssistantHistoryTurns is how much conversation rides along. Same figure as the
// ask panel it replaces.
const MaxAssistantHistoryTurns = 6

// AssistantAsk answers a read-only question about one book (AskService).
type AssistantAsk interface {
	Ask(ctx context.Context, userID string, cmd AskCommand) (AskResult, error)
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
	Config     ConfigSource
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
	config     ConfigSource
	now        func() time.Time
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
		config:     args.Config,
		now:        now,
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
	// TaskID is set when the turn started a recognition task (see Task 11).
	TaskID string `json:"task_id,omitempty"`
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

	aiConfig, err := s.config.GetAIConfig(ctx)
	if err != nil {
		return AssistantTurnResult{}, err
	}
	index := s.buildIndex(ctx, userID)
	history := cmd.History
	if len(history) > MaxAssistantHistoryTurns*2 {
		history = history[len(history)-MaxAssistantHistoryTurns*2:]
	}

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
		return s.answer(ctx, userID, message, route, history)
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
		Message: message, Book: book, Index: index, History: history,
		Today: s.now().In(marketZone()).Format("2006-01-02"),
	}
	proposal, err := s.extract(ctx, route.Intent, extractReq, aiConfig)
	if err != nil {
		// Extraction failed to parse or the model answered something unusable. The
		// conversation is fine; only this turn was wasted.
		return AssistantTurnResult{
			Reply:     "这句话我没读成一条能确认的改动，换个说法再试试？",
			Proposals: []domain.Proposal{},
		}, nil
	}
	proposal.PortfolioID = route.PortfolioID
	proposal.Summary = "我理解成：" + proposal.Kind.Label()
	proposal.Problems = domain.ValidateProposal(proposal, book, s.now())
	return AssistantTurnResult{Proposals: []domain.Proposal{proposal}}, nil
}

// extract dispatches to the intent's own extractor and wraps the payload.
func (s *AssistantService) extract(
	ctx context.Context, intent AssistantIntent, req AssistantExtractRequest, config domain.AIConfig,
) (domain.Proposal, error) {
	if s.extractors == nil {
		return domain.Proposal{}, fmt.Errorf("assistant: no extractors wired")
	}
	switch intent {
	case IntentAddTrade:
		payload, err := s.extractors.Trade(ctx, req, config)
		if err != nil {
			return domain.Proposal{}, err
		}
		return domain.Proposal{Kind: domain.ProposalAddTrade, Trade: &payload}, nil
	case IntentPatchHoldings:
		payload, err := s.extractors.Holdings(ctx, req, config)
		if err != nil {
			return domain.Proposal{}, err
		}
		return domain.Proposal{Kind: domain.ProposalPatchHoldings, Holdings: &payload}, nil
	case IntentWatchlistAdd:
		payload, err := s.extractors.Watchlist(ctx, req, config)
		if err != nil {
			return domain.Proposal{}, err
		}
		return domain.Proposal{Kind: domain.ProposalWatchlistAdd, Watchlist: &payload}, nil
	case IntentCreateAlert:
		payload, err := s.extractors.Alert(ctx, req, config)
		if err != nil {
			return domain.Proposal{}, err
		}
		// The rule needs its book before ValidateAlertRule will accept it.
		payload.Rule.PortfolioID = req.Book.ID
		return domain.Proposal{Kind: domain.ProposalCreateAlert, Alert: &payload}, nil
	}
	return domain.Proposal{}, fmt.Errorf("assistant: no extractor for intent %q", intent)
}

// answer routes a question to the existing per-book ask service.
//
// Still one book at a time: AskService builds its context per portfolio, so an
// account-wide question has nothing to be answered from. Saying so beats answering
// from whichever book happened to be open.
func (s *AssistantService) answer(
	ctx context.Context, userID, message string, route AssistantRoute, history []AssistantTurnMessage,
) (AssistantTurnResult, error) {
	if s.ask == nil {
		return AssistantTurnResult{Reply: "本服务没有开启问答。", Proposals: []domain.Proposal{}}, nil
	}
	if route.PortfolioID == "" {
		return AssistantTurnResult{
			Reply:     "这个问题要针对某一本账才能答——先打开那本账，或者告诉我是哪本。",
			Proposals: []domain.Proposal{},
		}, nil
	}
	turns := make([]AskTurn, 0, len(history)/2)
	for i := 0; i+1 < len(history); i += 2 {
		turns = append(turns, AskTurn{Question: history[i].Content, Answer: history[i+1].Content})
	}
	result, err := s.ask.Ask(ctx, userID, AskCommand{
		PortfolioID: route.PortfolioID, Question: message, History: turns,
	})
	if err != nil {
		return AssistantTurnResult{}, err
	}
	reply := result.Answer
	if len(result.ContextNotes) > 0 {
		reply += "\n\n（" + strings.Join(result.ContextNotes, "；") + "）"
	}
	return AssistantTurnResult{Reply: reply, Proposals: []domain.Proposal{}}, nil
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
```

如果 `marketZone()` 在 `application` 包里不可见，就用 `internal/domain` 里那个（`grep -rn "func marketZone" internal/`），或在本文件内复制一份同样的实现并注明理由。

- [ ] **Step 4: 跑测试确认通过**

Run: `cd /Users/ws.qiu/GolandProjects/personal/market/backend && gofmt -w . && $HOME/sdk/go1.24.3/bin/go test -count=1 -run TestTurn ./internal/application/`
Expected: PASS（11 个用例）

- [ ] **Step 5: 全包回归 + 提交**

Run: `cd /Users/ws.qiu/GolandProjects/personal/market/backend && test -z "$(gofmt -l .)" && $HOME/sdk/go1.24.3/bin/go vet ./... && $HOME/sdk/go1.24.3/bin/go test -count=1 -p 2 ./... 2>&1 | grep -E "^(FAIL|---)"`
Expected: 无输出

```bash
git add backend/internal/application/assistant_service.go backend/internal/application/assistant_turn_test.go
git commit -m "feat(assistant): turn one message into a proposal

Route, dispatch to the intent's extractor, validate, return. Validation runs here
rather than only at apply, so a card shows its problems immediately instead of failing
after the user commits to it.

The failure taxonomy is the load-bearing part. A provider that is down returns an
error the handler renders as an upstream failure to retry; output that cannot be
parsed returns a normal result carrying an explanation, because the conversation is
fine and only this turn was wasted. Collapsing the two would make a dead provider look
like a user who cannot express themselves.

A book the router could not identify stays empty for the UI to ask about. Questions
still go to the existing per-book ask service, and one with no book named says so
rather than answering from whichever book happened to be open — AskService builds its
context per portfolio, so an account-wide question has nothing to be answered from."
```

---

### Task 6: `Apply` 分派 + 扫描守卫

唯一会写库的地方。**它必须重新校验**，因为客户端可以编辑提案——包括把 `problems` 字段删掉。

**最容易写错的一处**：`PortfolioManagementService.Update` 收的是**整本账**，所以改一行持仓时必须把 name / description / cash / risk_profile 一起带回去，否则会把它们清空。有一条测试专门盯这个。

**Files:**
- Create: `backend/internal/application/assistant_apply.go`
- Test: `backend/internal/application/assistant_apply_test.go`
- Test: `backend/internal/application/assistant_scope_test.go`

**Interfaces:**
- Consumes: `TradeCommand`、`UpdatePortfolioCommand`、`WatchlistCommand`、`domain.AlertRule`、`domain.ValidateProposal`
- Produces:
  - `type AssistantTrades interface { Create(ctx context.Context, userID, portfolioID string, cmd TradeCommand) (string, error) }`
  - `type AssistantBookWriter interface { Update(ctx context.Context, userID, id string, cmd UpdatePortfolioCommand) error }`
  - `type AssistantWatchlistWriter interface { List(ctx context.Context, userID string) ([]domain.Watchlist, error); Create(ctx context.Context, userID string, cmd WatchlistCommand) (string, error); Update(ctx context.Context, userID, id string, cmd WatchlistCommand) error }`
  - `type AssistantAlertWriter interface { CreateRule(ctx context.Context, userID string, rule domain.AlertRule) (string, error) }`
  - `type AssistantApplyResult struct { Applied string; Problems []string }`
  - `func (s *AssistantService) Apply(ctx context.Context, userID string, p domain.Proposal) (AssistantApplyResult, error)`
  - `AssistantServiceArgs` 追加 `Trades`、`BookWriter`、`WatchlistWriter`、`AlertWriter`

- [ ] **Step 1: 写失败的测试**

创建 `backend/internal/application/assistant_apply_test.go`：

```go
package application

import (
	"context"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
)

type spyTrades struct {
	gotBook string
	gotCmd  TradeCommand
	calls   int
}

func (s *spyTrades) Create(_ context.Context, _, portfolioID string, cmd TradeCommand) (string, error) {
	s.calls++
	s.gotBook, s.gotCmd = portfolioID, cmd
	return "t1", nil
}

type spyBookWriter struct {
	gotID  string
	gotCmd UpdatePortfolioCommand
	calls  int
}

func (s *spyBookWriter) Update(_ context.Context, _, id string, cmd UpdatePortfolioCommand) error {
	s.calls++
	s.gotID, s.gotCmd = id, cmd
	return nil
}

type spyWatchlists struct {
	lists     []domain.Watchlist
	created   []WatchlistCommand
	updatedID string
	updated   []WatchlistCommand
}

func (s *spyWatchlists) List(context.Context, string) ([]domain.Watchlist, error) {
	return s.lists, nil
}
func (s *spyWatchlists) Create(_ context.Context, _ string, cmd WatchlistCommand) (string, error) {
	s.created = append(s.created, cmd)
	return "w1", nil
}
func (s *spyWatchlists) Update(_ context.Context, _, id string, cmd WatchlistCommand) error {
	s.updatedID = id
	s.updated = append(s.updated, cmd)
	return nil
}

type spyAlerts struct {
	created []domain.AlertRule
}

func (s *spyAlerts) CreateRule(_ context.Context, _ string, rule domain.AlertRule) (string, error) {
	s.created = append(s.created, rule)
	return "a1", nil
}

// richBook has every field Update could wipe if the apply forgets to carry it.
func richBook() domain.Portfolio {
	return domain.Portfolio{
		ID: "p1", Name: "主组合", Description: "长期持有", CashAmount: 500,
		RiskProfile: domain.RiskProfileAggressive,
		Holdings: []domain.Holding{
			{Code: "110022", Name: "易方达消费", Amount: 10000, CostAmount: 9000, HoldingGain: 1000},
			{Code: "005827", Name: "易方达蓝筹", Amount: 4000},
		},
	}
}

func applyService(trades *spyTrades, books *spyBookWriter, lists *spyWatchlists, alerts *spyAlerts) *AssistantService {
	return NewAssistantService(AssistantServiceArgs{
		Portfolios:      stubAssistantPortfolios{books: []domain.Portfolio{richBook()}},
		Trades:          trades,
		BookWriter:      books,
		WatchlistWriter: lists,
		AlertWriter:     alerts,
		Now:             func() time.Time { return time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC) },
	})
}

func tradeProposal() domain.Proposal {
	shares := 500.0
	return domain.Proposal{
		Kind: domain.ProposalAddTrade, PortfolioID: "p1",
		Trade: &domain.TradeProposal{
			Code: "110022", Name: "易方达消费", Side: domain.TradeSideBuy,
			TradeDate: "2026-08-19", Amount: 1000, Shares: &shares, Fee: 1.5,
		},
	}
}

func TestApplyWritesATradeThroughTheTradeService(t *testing.T) {
	trades := &spyTrades{}
	got, err := applyService(trades, nil, nil, nil).Apply(context.Background(), "u1", tradeProposal())
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if trades.calls != 1 || trades.gotBook != "p1" {
		t.Fatalf("calls=%d book=%q", trades.calls, trades.gotBook)
	}
	if trades.gotCmd.Amount != 1000 || trades.gotCmd.Shares == nil || *trades.gotCmd.Shares != 500 {
		t.Fatalf("cmd = %+v", trades.gotCmd)
	}
	if got.Applied == "" {
		t.Fatal("apply said nothing about what it did")
	}
}

// 客户端可以编辑提案，所以服务端不能相信它送回来的任何东西——包括「没有 problems」。
func TestApplyRevalidatesEvenWhenTheClientStrippedTheProblems(t *testing.T) {
	trades := &spyTrades{}
	p := tradeProposal()
	p.Trade.Amount = 0 // 会被 NormalizeTrade 拒绝
	p.Problems = nil   // 客户端「清干净了」

	got, err := applyService(trades, nil, nil, nil).Apply(context.Background(), "u1", p)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(got.Problems) == 0 {
		t.Fatal("a proposal that fails validation was applied")
	}
	if trades.calls != 0 {
		t.Fatal("something was written despite the validation failure")
	}
}

// 账本为空说明界面本该先问的没问，绝不能随便挑一本写进去。
func TestApplyRefusesAProposalWithNoBook(t *testing.T) {
	trades := &spyTrades{}
	p := tradeProposal()
	p.PortfolioID = ""

	got, _ := applyService(trades, nil, nil, nil).Apply(context.Background(), "u1", p)
	if len(got.Problems) == 0 || trades.calls != 0 {
		t.Fatalf("result = %+v calls=%d", got, trades.calls)
	}
}

// Update 收的是整本账。改一行时不把其余字段带回去，就等于顺手清空了名字、描述、
// 现金和风险档位。
func TestApplyPatchingOneRowKeepsEverythingElse(t *testing.T) {
	books := &spyBookWriter{}
	amount := 11000.0
	p := domain.Proposal{
		Kind: domain.ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &domain.HoldingsProposal{Patches: []domain.HoldingPatch{
			{Code: "110022", Amount: &amount},
		}},
	}
	if _, err := applyService(nil, books, nil, nil).Apply(context.Background(), "u1", p); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if books.calls != 1 || books.gotID != "p1" {
		t.Fatalf("calls=%d id=%q", books.calls, books.gotID)
	}
	cmd := books.gotCmd
	if cmd.Name != "主组合" || cmd.Description != "长期持有" || cmd.CashAmount != 500 {
		t.Fatalf("the apply wiped a field it was not asked to touch: %+v", cmd)
	}
	if cmd.RiskProfile != domain.RiskProfileAggressive {
		t.Fatalf("risk profile = %q", cmd.RiskProfile)
	}
	if len(cmd.Holdings) != 2 {
		t.Fatalf("holdings = %+v", cmd.Holdings)
	}
	for _, h := range cmd.Holdings {
		if h.Code == "110022" && h.Amount != 11000 {
			t.Fatalf("the patched row = %+v", h)
		}
		// 没提到的那一行必须一个字节都没动。
		if h.Code == "005827" && h.Amount != 4000 {
			t.Fatalf("an untouched row was changed: %+v", h)
		}
	}
}

// 持有收益在别处就是「金额 − 成本」，改了金额不重算会让同一行出现两个矛盾的数。
func TestApplyPatchingAnAmountRecomputesTheGain(t *testing.T) {
	books := &spyBookWriter{}
	amount := 11000.0
	p := domain.Proposal{
		Kind: domain.ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &domain.HoldingsProposal{Patches: []domain.HoldingPatch{{Code: "110022", Amount: &amount}}},
	}
	if _, err := applyService(nil, books, nil, nil).Apply(context.Background(), "u1", p); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	for _, h := range books.gotCmd.Holdings {
		if h.Code == "110022" && h.HoldingGain != 2000 {
			t.Fatalf("holding gain = %.2f, want 11000 − 9000", h.HoldingGain)
		}
	}
}

func TestApplyRemovingARowDropsIt(t *testing.T) {
	books := &spyBookWriter{}
	p := domain.Proposal{
		Kind: domain.ProposalPatchHoldings, PortfolioID: "p1",
		Holdings: &domain.HoldingsProposal{Patches: []domain.HoldingPatch{{Code: "005827", Remove: true}}},
	}
	if _, err := applyService(nil, books, nil, nil).Apply(context.Background(), "u1", p); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(books.gotCmd.Holdings) != 1 || books.gotCmd.Holdings[0].Code != "110022" {
		t.Fatalf("holdings = %+v", books.gotCmd.Holdings)
	}
}

// 名字对上了就往里追加，而不是建第二个同名名单。
func TestApplyAppendsToAnExistingWatchlist(t *testing.T) {
	lists := &spyWatchlists{lists: []domain.Watchlist{
		{ID: "w1", Name: "候选池", Items: []domain.WatchlistItem{{Code: "110022"}}},
	}}
	p := domain.Proposal{
		Kind: domain.ProposalWatchlistAdd,
		Watchlist: &domain.WatchlistProposal{
			Name: "候选池", Items: []domain.WatchlistItem{{Code: "600519", Note: "等回调"}},
		},
	}
	if _, err := applyService(nil, nil, lists, nil).Apply(context.Background(), "u1", p); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(lists.created) != 0 {
		t.Fatalf("created a duplicate list: %+v", lists.created)
	}
	if lists.updatedID != "w1" || len(lists.updated) != 1 || len(lists.updated[0].Items) != 2 {
		t.Fatalf("update = %q %+v", lists.updatedID, lists.updated)
	}
}

func TestApplyCreatesAWatchlistThatDoesNotExist(t *testing.T) {
	lists := &spyWatchlists{}
	p := domain.Proposal{
		Kind:      domain.ProposalWatchlistAdd,
		Watchlist: &domain.WatchlistProposal{Name: "新池子", Items: []domain.WatchlistItem{{Code: "600519"}}},
	}
	if _, err := applyService(nil, nil, lists, nil).Apply(context.Background(), "u1", p); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(lists.created) != 1 || lists.created[0].Name != "新池子" {
		t.Fatalf("created = %+v", lists.created)
	}
}

func TestApplyCreatesAnAlertRule(t *testing.T) {
	alerts := &spyAlerts{}
	p := domain.Proposal{
		Kind: domain.ProposalCreateAlert, PortfolioID: "p1",
		Alert: &domain.AlertProposal{Rule: domain.AlertRule{
			PortfolioID: "p1", Name: "茅台跌破 1600", Metric: domain.MetricHoldingPriceAbs,
			Comparator: domain.ComparatorLT, Threshold: 1600, Code: "600519",
			Severity: domain.SeverityWarning, Enabled: true,
		}},
	}
	if _, err := applyService(nil, nil, nil, alerts).Apply(context.Background(), "u1", p); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(alerts.created) != 1 || alerts.created[0].Name != "茅台跌破 1600" {
		t.Fatalf("created = %+v", alerts.created)
	}
}

// 导入提案是一条深链，它的「执行」是用户去导入预览页确认，不是在这里写。
func TestApplyRefusesAnImportProposal(t *testing.T) {
	p := domain.Proposal{
		Kind: domain.ProposalImportHoldings, PortfolioID: "p1",
		Import: &domain.ImportProposal{ImportID: "i1", Recognized: 12},
	}
	got, _ := applyService(nil, nil, nil, nil).Apply(context.Background(), "u1", p)
	if len(got.Problems) == 0 {
		t.Fatalf("result = %+v", got)
	}
	if !strings.Contains(strings.Join(got.Problems, " "), "导入预览") {
		t.Fatalf("problems = %v", got.Problems)
	}
}

// 端口没接的能力要明说，不能静默地什么都不做然后回一句「已完成」。
func TestApplyRefusesWhenThePortIsNotWired(t *testing.T) {
	got, _ := NewAssistantService(AssistantServiceArgs{
		Portfolios: stubAssistantPortfolios{books: []domain.Portfolio{richBook()}},
		Now:        func() time.Time { return time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC) },
	}).Apply(context.Background(), "u1", tradeProposal())
	if len(got.Problems) == 0 {
		t.Fatalf("result = %+v", got)
	}
}
```

- [ ] **Step 2: 写扫描守卫的测试**

创建 `backend/internal/application/assistant_scope_test.go`：

```go
package application

import (
	"os"
	"strings"
	"testing"
)

// The assistant's whole safety story is that it has no write path of its own: every
// change goes through the same service a form calls, so every guard those services
// carry applies for free. That is a property, not a coincidence — and a property has
// to be enforced, or the next person adding an intent reaches for the repository
// because it is one line shorter.
//
// Scanned rather than asserted per call site, like archived_scope_test.go and
// user_scoping_test.go: the failure to catch is the next file, not this one.
func TestAssistantNeverTouchesARepositoryDirectly(t *testing.T) {
	files := []string{
		"assistant_service.go",
		"assistant_apply.go",
		"assistant_index.go",
		"assistant_route.go",
	}
	// Names that only appear on a repository. A service method never looks like this.
	banned := []string{
		"repository.New",
		".db.",
		"sqlx.",
		"ExecContext",
		"QueryContext",
		"SelectContext",
	}
	for _, name := range files {
		body, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v — the file was renamed and this list went stale", name, err)
		}
		for _, needle := range banned {
			if strings.Contains(string(body), needle) {
				t.Errorf("%s reaches for %q. Every assistant write must go through an "+
					"application service, so the guards those services carry keep applying.",
					name, needle)
			}
		}
	}
}
```

- [ ] **Step 3: 跑测试确认失败**

Run: `$HOME/sdk/go1.24.3/bin/go test -count=1 -run 'TestApply|TestAssistantNeverTouches' ./internal/application/`
Expected: FAIL，`unknown field Trades in struct literal`

- [ ] **Step 4: 写实现**

先在 `assistant_service.go` 的 `AssistantServiceArgs` 与 `AssistantService` 各加四个字段并在 `NewAssistantService` 里传递：

```go
// 加到 AssistantServiceArgs
	Trades          AssistantTrades
	BookWriter      AssistantBookWriter
	WatchlistWriter AssistantWatchlistWriter
	AlertWriter     AssistantAlertWriter

// 加到 AssistantService
	trades          AssistantTrades
	bookWriter      AssistantBookWriter
	watchlistWriter AssistantWatchlistWriter
	alertWriter     AssistantAlertWriter

// 加到 NewAssistantService 的返回值里
		trades:          args.Trades,
		bookWriter:      args.BookWriter,
		watchlistWriter: args.WatchlistWriter,
		alertWriter:     args.AlertWriter,
```

创建 `backend/internal/application/assistant_apply.go`：

```go
package application

import (
	"context"
	"fmt"
	"math"

	"market-backend/internal/domain"
)

// AssistantTrades records one ledger row (TradeService).
type AssistantTrades interface {
	Create(ctx context.Context, userID, portfolioID string, cmd TradeCommand) (string, error)
}

// AssistantBookWriter writes a whole book (PortfolioManagementService).
type AssistantBookWriter interface {
	Update(ctx context.Context, userID, id string, cmd UpdatePortfolioCommand) error
}

// AssistantWatchlistWriter reads and writes watchlists (WatchlistService).
type AssistantWatchlistWriter interface {
	List(ctx context.Context, userID string) ([]domain.Watchlist, error)
	Create(ctx context.Context, userID string, cmd WatchlistCommand) (string, error)
	Update(ctx context.Context, userID, id string, cmd WatchlistCommand) error
}

// AssistantAlertWriter creates a rule (AlertService).
type AssistantAlertWriter interface {
	CreateRule(ctx context.Context, userID string, rule domain.AlertRule) (string, error)
}

// AssistantApplyResult is what an apply did, or why it did nothing.
type AssistantApplyResult struct {
	Applied string `json:"applied,omitempty"`
	// Problems means nothing was written. The proposal comes back from a client that
	// could have edited it, so this is where a bad edit is caught.
	Problems []string `json:"problems,omitempty"`
}

// Apply performs one confirmed proposal.
//
// It revalidates first. The client echoes the proposal back and may legitimately have
// edited a figure in it — which is the point, a slightly wrong extraction should not
// send anyone back to a form — so nothing it sends can be trusted, including the
// absence of problems.
//
// Every write goes through the service a form calls. The assistant therefore has no
// write path of its own and cannot bypass a guard those services carry;
// assistant_scope_test.go keeps that true.
func (s *AssistantService) Apply(
	ctx context.Context, userID string, p domain.Proposal,
) (AssistantApplyResult, error) {
	if p.Kind == domain.ProposalImportHoldings {
		return AssistantApplyResult{Problems: []string{
			"截图导入要在导入预览页确认基金匹配，这里不能直接写入",
		}}, nil
	}

	book := s.book(ctx, userID, p.PortfolioID)
	if problems := domain.ValidateProposal(p, book, s.now()); len(problems) > 0 {
		return AssistantApplyResult{Problems: problems}, nil
	}

	switch p.Kind {
	case domain.ProposalAddTrade:
		if p.PortfolioID == "" {
			return AssistantApplyResult{Problems: []string{"还没有选择要记到哪本账"}}, nil
		}
		if s.trades == nil {
			return AssistantApplyResult{Problems: []string{"本服务未启用交易流水"}}, nil
		}
		if _, err := s.trades.Create(ctx, userID, p.PortfolioID, TradeCommand{
			Code: p.Trade.Code, Name: p.Trade.Name, Side: p.Trade.Side,
			TradeDate: p.Trade.TradeDate, Amount: p.Trade.Amount,
			Shares: p.Trade.Shares, Fee: p.Trade.Fee, Note: p.Trade.Note,
		}); err != nil {
			return AssistantApplyResult{}, err
		}
		return AssistantApplyResult{Applied: fmt.Sprintf("已记一笔流水：%s %s %.2f",
			p.Trade.TradeDate, p.Trade.Side.Label(), p.Trade.Amount)}, nil

	case domain.ProposalPatchHoldings:
		if p.PortfolioID == "" {
			return AssistantApplyResult{Problems: []string{"还没有选择要改哪本账"}}, nil
		}
		if s.bookWriter == nil {
			return AssistantApplyResult{Problems: []string{"本服务未启用组合编辑"}}, nil
		}
		cmd, changed := patchBook(book, *p.Holdings)
		if changed == 0 {
			return AssistantApplyResult{Problems: []string{"这条提案没有改到任何东西"}}, nil
		}
		if err := s.bookWriter.Update(ctx, userID, p.PortfolioID, cmd); err != nil {
			return AssistantApplyResult{}, err
		}
		return AssistantApplyResult{Applied: fmt.Sprintf("已改动 %d 处持仓", changed)}, nil

	case domain.ProposalWatchlistAdd:
		if s.watchlistWriter == nil {
			return AssistantApplyResult{Problems: []string{"本服务未启用观察名单"}}, nil
		}
		return s.applyWatchlist(ctx, userID, *p.Watchlist)

	case domain.ProposalCreateAlert:
		if p.PortfolioID == "" {
			return AssistantApplyResult{Problems: []string{"还没有选择这条告警属于哪本账"}}, nil
		}
		if s.alertWriter == nil {
			return AssistantApplyResult{Problems: []string{"本服务未启用告警"}}, nil
		}
		rule := p.Alert.Rule
		rule.PortfolioID = p.PortfolioID
		if _, err := s.alertWriter.CreateRule(ctx, userID, rule); err != nil {
			return AssistantApplyResult{}, err
		}
		return AssistantApplyResult{Applied: "已建告警：" + rule.Name}, nil
	}
	return AssistantApplyResult{Problems: []string{
		fmt.Sprintf("不认识的提案类型 %q", p.Kind),
	}}, nil
}

// patchBook applies the row changes to a copy of the book and returns the whole
// command.
//
// The whole book, because Update takes the whole book: sending only the changed rows
// would wipe the name, the description, the cash and the risk profile. 持有收益 is
// recomputed for any row whose amount moved, because it is 金额 − 成本 everywhere
// else and two disagreeing numbers on one row is worse than a stale one.
func patchBook(book domain.Portfolio, proposal domain.HoldingsProposal) (UpdatePortfolioCommand, int) {
	byCode := map[string]domain.HoldingPatch{}
	for _, patch := range proposal.Patches {
		byCode[domain.NormalizeCode(patch.Code)] = patch
	}

	changed := 0
	holdings := make([]domain.Holding, 0, len(book.Holdings))
	for _, holding := range book.Holdings {
		patch, found := byCode[domain.NormalizeCode(holding.Code)]
		if !found {
			holdings = append(holdings, holding)
			continue
		}
		if patch.Remove {
			changed++
			continue
		}
		if patch.Amount != nil {
			holding.Amount = *patch.Amount
			changed++
		}
		if patch.CostAmount != nil {
			holding.CostAmount = *patch.CostAmount
			changed++
		}
		if holding.CostAmount > 0 {
			// Only where a cost exists: a gain against a zero cost would report the
			// whole position as profit.
			holding.HoldingGain = math.Round((holding.Amount-holding.CostAmount)*100) / 100
		}
		holdings = append(holdings, holding)
	}

	cash := book.CashAmount
	if proposal.CashAmount != nil {
		cash = *proposal.CashAmount
		changed++
	}
	return UpdatePortfolioCommand{
		Name:        book.Name,
		Description: book.Description,
		CashAmount:  cash,
		RiskProfile: book.RiskProfile,
		Holdings:    holdings,
	}, changed
}

// applyWatchlist appends to a list of that name, or creates one.
//
// Appending rather than replacing: the proposal carries what the turn asked to add,
// not the list as it should end up, and replacing would silently drop everything the
// user put there earlier.
func (s *AssistantService) applyWatchlist(
	ctx context.Context, userID string, proposal domain.WatchlistProposal,
) (AssistantApplyResult, error) {
	lists, err := s.watchlistWriter.List(ctx, userID)
	if err != nil {
		return AssistantApplyResult{}, err
	}
	for _, list := range lists {
		if list.Name != proposal.Name {
			continue
		}
		held := map[string]bool{}
		for _, item := range list.Items {
			held[domain.NormalizeCode(item.Code)] = true
		}
		items := append([]domain.WatchlistItem{}, list.Items...)
		added := 0
		for _, item := range proposal.Items {
			if held[domain.NormalizeCode(item.Code)] {
				continue
			}
			items = append(items, item)
			added++
		}
		if added == 0 {
			return AssistantApplyResult{Problems: []string{"这些标的已经在名单里了"}}, nil
		}
		if err := s.watchlistWriter.Update(ctx, userID, list.ID, WatchlistCommand{
			Name: list.Name, Items: items,
		}); err != nil {
			return AssistantApplyResult{}, err
		}
		return AssistantApplyResult{Applied: fmt.Sprintf("已加入「%s」%d 个标的", list.Name, added)}, nil
	}
	if _, err := s.watchlistWriter.Create(ctx, userID, WatchlistCommand{
		Name: proposal.Name, Items: proposal.Items,
	}); err != nil {
		return AssistantApplyResult{}, err
	}
	return AssistantApplyResult{Applied: fmt.Sprintf("已新建观察名单「%s」，含 %d 个标的",
		proposal.Name, len(proposal.Items))}, nil
}
```

- [ ] **Step 5: 跑测试确认通过**

Run: `cd /Users/ws.qiu/GolandProjects/personal/market/backend && gofmt -w . && $HOME/sdk/go1.24.3/bin/go test -count=1 -run 'TestApply|TestAssistantNeverTouches' ./internal/application/`
Expected: PASS（12 个用例）

如果 `TestApplyRefusesAProposalWithNoBook` 因为 `ValidateProposal` 先报了别的问题而失败，把断言改成「有 problems 且什么都没写」即可——顺序不重要，拒绝才重要。

- [ ] **Step 6: 全包回归 + 提交**

Run: `cd /Users/ws.qiu/GolandProjects/personal/market/backend && test -z "$(gofmt -l .)" && $HOME/sdk/go1.24.3/bin/go vet ./... && $HOME/sdk/go1.24.3/bin/go test -count=1 -p 2 ./... 2>&1 | grep -E "^(FAIL|---)"`
Expected: 无输出

```bash
git add backend/internal/application/assistant_apply.go backend/internal/application/assistant_service.go backend/internal/application/assistant_apply_test.go backend/internal/application/assistant_scope_test.go
git commit -m "feat(assistant): apply a confirmed proposal through the services a form calls

The only place the assistant writes. It revalidates first, because the client echoes
the proposal back and may legitimately have edited a figure in it — that is the point,
a slightly wrong extraction should not send anyone back to a form — so nothing it sends
can be trusted, including the absence of problems.

Every write goes through the service a form calls, so every guard those services carry
applies for free. A scanning test keeps that a rule rather than a fact that happens to
be true today: the next person adding an intent would otherwise reach for the
repository because it is one line shorter.

Two traps the tests pin. Update takes the whole book, so patching one row carries the
name, description, cash and risk profile back with it — sending only the changed rows
would wipe them. And a watchlist proposal is appended rather than substituted: it
carries what this turn asked to add, not the list as it should end up, so replacing
would silently drop everything the user put there earlier."
```

---

### Task 7: 两个端点、限流与装配

后端到这一步就完整可用了（纯文本部分）。错误映射照 `AskHandler.Ask` 的形状来。

**Files:**
- Create: `backend/internal/interfaces/http/handlers_assistant.go`
- Modify: `backend/internal/interfaces/http/router.go`
- Modify: `backend/main.go`
- Test: `backend/internal/interfaces/http/handlers_assistant_test.go`

**Interfaces:**
- Consumes: `application.AssistantTurnCommand` / `AssistantTurnResult` / `AssistantApplyResult`、`domain.Proposal`、`writeError`、`writeInternalError`、`currentUserID`、`simpleRateLimit`、`requireJSONContentType`
- Produces:
  - `type AssistantUseCase interface { Turn(...); Apply(...) }`
  - `func NewAssistantHandler(a AssistantUseCase) AssistantHandler`
  - `AssistantHandler.Turn` / `AssistantHandler.Apply`
  - `const assistantTurnsPerMinute = 12`
  - `RouterArgs.AssistantHandler`

- [ ] **Step 1: 写失败的测试**

创建 `backend/internal/interfaces/http/handlers_assistant_test.go`：

```go
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeAssistantUC struct {
	turnResult  application.AssistantTurnResult
	turnErr     error
	applyResult application.AssistantApplyResult
	applyErr    error
	gotTurn     application.AssistantTurnCommand
	gotProposal domain.Proposal
	turns       int
}

func (f *fakeAssistantUC) Turn(_ context.Context, _ string, cmd application.AssistantTurnCommand) (application.AssistantTurnResult, error) {
	f.turns++
	f.gotTurn = cmd
	return f.turnResult, f.turnErr
}

func (f *fakeAssistantUC) Apply(_ context.Context, _ string, p domain.Proposal) (application.AssistantApplyResult, error) {
	f.gotProposal = p
	return f.applyResult, f.applyErr
}

func assistantRouter(uc *fakeAssistantUC) http.Handler {
	return newTestRouter(RouterArgs{
		AssistantHandler: NewAssistantHandler(uc),
		AllowedOrigins:   []string{"*"},
	})
}

func postJSON(t *testing.T, r http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestAssistantTurnReturnsTheProposals(t *testing.T) {
	uc := &fakeAssistantUC{turnResult: application.AssistantTurnResult{
		Proposals: []domain.Proposal{{
			Kind: domain.ProposalAddTrade, Summary: "我理解成：记一笔流水", PortfolioID: "p1",
			Trade: &domain.TradeProposal{Code: "110022", Side: domain.TradeSideBuy, Amount: 1000},
		}},
	}}
	rec := postJSON(t, assistantRouter(uc), "/api/assistant/turn",
		`{"message":"昨天买了 1000 块 110022","portfolio_id":"p1"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out application.AssistantTurnResult
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Proposals) != 1 || out.Proposals[0].Trade == nil {
		t.Fatalf("proposals = %+v", out.Proposals)
	}
	// 当前账本要传下去——它是「加进哪本账」最好的线索。
	if uc.gotTurn.CurrentPortfolioID != "p1" {
		t.Fatalf("portfolio id = %q", uc.gotTurn.CurrentPortfolioID)
	}
}

// 输入不合法是 400，provider 挂了是 500/502 —— 两者不能混。
func TestAssistantTurnMapsAValidationErrorTo400(t *testing.T) {
	uc := &fakeAssistantUC{turnErr: domain.ErrInvalidPortfolio}
	rec := postJSON(t, assistantRouter(uc), "/api/assistant/turn", `{"message":"  "}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestAssistantTurnMapsAProviderFailureToAServerError(t *testing.T) {
	uc := &fakeAssistantUC{turnErr: errors.New("upstream down")}
	rec := postJSON(t, assistantRouter(uc), "/api/assistant/turn", `{"message":"x"}`)
	if rec.Code < 500 {
		t.Fatalf("status=%d, want a 5xx for a provider failure", rec.Code)
	}
}

func TestAssistantApplyReportsWhatItDid(t *testing.T) {
	uc := &fakeAssistantUC{applyResult: application.AssistantApplyResult{Applied: "已记一笔流水"}}
	rec := postJSON(t, assistantRouter(uc), "/api/assistant/apply",
		`{"proposal":{"kind":"add_trade","portfolio_id":"p1","trade":{"code":"110022","side":"buy","trade_date":"2026-08-19","amount":1000}}}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.gotProposal.Kind != domain.ProposalAddTrade || uc.gotProposal.Trade == nil {
		t.Fatalf("proposal = %+v", uc.gotProposal)
	}
	if uc.gotProposal.Trade.Amount != 1000 {
		t.Fatalf("amount = %.2f", uc.gotProposal.Trade.Amount)
	}
}

// 校验没过是一次正常的回答：什么都没写，但这不是错误。
func TestAssistantApplyReturns200WithProblems(t *testing.T) {
	uc := &fakeAssistantUC{applyResult: application.AssistantApplyResult{
		Problems: []string{"流水无效：请填写金额"},
	}}
	rec := postJSON(t, assistantRouter(uc), "/api/assistant/apply",
		`{"proposal":{"kind":"add_trade","portfolio_id":"p1","trade":{"code":"110022","side":"buy","amount":0}}}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var out application.AssistantApplyResult
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Problems) != 1 {
		t.Fatalf("problems = %+v", out.Problems)
	}
}

func TestAssistantApplyRejectsAMalformedBody(t *testing.T) {
	rec := postJSON(t, assistantRouter(&fakeAssistantUC{}), "/api/assistant/apply", `{oops`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}

// 每轮至少两次模型调用，而抽屉是全局的、随手一个回车就是一次调用。全局 60/分钟
// 对这个太宽。
func TestAssistantTurnIsRateLimitedHarderThanTheGlobalLimit(t *testing.T) {
	uc := &fakeAssistantUC{}
	r := assistantRouter(uc)
	limited := false
	for i := 0; i < assistantTurnsPerMinute+2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/assistant/turn", strings.NewReader(`{"message":"x"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.20:1234"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatalf("%d turns went through unthrottled", assistantTurnsPerMinute+2)
	}
	if assistantTurnsPerMinute > 30 {
		t.Fatalf("%d a minute is not a meaningful bound on model calls", assistantTurnsPerMinute)
	}
}

// 确认一笔提案不该被聊天的额度限制住——用户可能一次确认好几张卡。
func TestAssistantApplyIsNotBoundByTheTurnLimit(t *testing.T) {
	uc := &fakeAssistantUC{applyResult: application.AssistantApplyResult{Applied: "ok"}}
	r := assistantRouter(uc)
	body := `{"proposal":{"kind":"watchlist_add","watchlist":{"name":"候选池","items":[{"code":"600519"}]}}}`
	for i := 0; i < assistantTurnsPerMinute+2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/assistant/apply", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.21:1234"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("apply %d was throttled by the turn limit", i+1)
		}
	}
}
```

把 `"context"` 加进 import。

- [ ] **Step 2: 跑测试确认失败**

Run: `$HOME/sdk/go1.24.3/bin/go test -count=1 -run TestAssistant ./internal/interfaces/http/`
Expected: FAIL，`undefined: NewAssistantHandler`

- [ ] **Step 3: 写 handler**

创建 `backend/internal/interfaces/http/handlers_assistant.go`：

```go
package httpapi

import (
	"context"
	"errors"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

// AssistantUseCase is the chat drawer's two operations (application.AssistantService).
type AssistantUseCase interface {
	Turn(ctx context.Context, userID string, cmd application.AssistantTurnCommand) (application.AssistantTurnResult, error)
	Apply(ctx context.Context, userID string, p domain.Proposal) (application.AssistantApplyResult, error)
}

type AssistantHandler struct {
	assistant AssistantUseCase
}

func NewAssistantHandler(a AssistantUseCase) AssistantHandler {
	return AssistantHandler{assistant: a}
}

// Turn classifies one message and answers with whatever it proposes.
func (h AssistantHandler) Turn(c *gin.Context) {
	if h.assistant == nil {
		writeError(c, http.StatusServiceUnavailable, "UNAVAILABLE", "本服务未启用 AI 助手")
		return
	}
	var cmd application.AssistantTurnCommand
	if err := c.ShouldBindJSON(&cmd); err != nil {
		writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", "请求格式不正确")
		return
	}
	result, err := h.assistant.Turn(c.Request.Context(), currentUserID(c), cmd)
	if err != nil {
		writeAssistantError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// assistantApplyBody wraps the echoed proposal.
type assistantApplyBody struct {
	Proposal domain.Proposal `json:"proposal"`
}

// Apply performs one confirmed proposal.
//
// Problems come back as a 200: nothing was written, but that is a normal answer to a
// proposal the user edited into an invalid state, not a failed request.
func (h AssistantHandler) Apply(c *gin.Context) {
	if h.assistant == nil {
		writeError(c, http.StatusServiceUnavailable, "UNAVAILABLE", "本服务未启用 AI 助手")
		return
	}
	var body assistantApplyBody
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", "请求格式不正确")
		return
	}
	result, err := h.assistant.Apply(c.Request.Context(), currentUserID(c), body.Proposal)
	if err != nil {
		writeAssistantError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// writeAssistantError keeps 「你的输入有问题」 apart from 「上游挂了」, which is the
// distinction the whole failure taxonomy rests on.
func writeAssistantError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "组合不存在")
	case errors.Is(err, domain.ErrInvalidPortfolio), errors.Is(err, domain.ErrInvalidAIConfig),
		errors.Is(err, domain.ErrInvalidTrade), errors.Is(err, domain.ErrInvalidAlert):
		writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", err.Error())
	default:
		writeInternalError(c, err)
	}
}
```

- [ ] **Step 4: 接路由**

在 `backend/internal/interfaces/http/router.go`：

1. `RouterArgs` 里加一行：`AssistantHandler AssistantHandler`
2. 在 `loginAttemptsPerMinute` 常量旁边加：

```go
// assistantTurnsPerMinute bounds chat turns from one address.
//
// Each turn is at least two model calls, and the drawer is global — a stray Enter is
// a call. The global 60 a minute is far too loose for something that may be spending a
// paid API's quota.
const assistantTurnsPerMinute = 12
```

3. 在 `api.POST("/portfolios/:id/ask", ...)` 那一行后面加：

```go
		api.POST("/assistant/turn", simpleRateLimit(assistantTurnsPerMinute, time.Minute),
			requireJSONContentType(), args.AssistantHandler.Turn)
		api.POST("/assistant/apply", requireJSONContentType(), args.AssistantHandler.Apply)
```

- [ ] **Step 5: 装配**

在 `backend/main.go` 里 `assetDetailService` 装配之后加（`askService`、`tradeService`、`portfolioMgmt`、`watchlistService`、`alertService`、`settingsService`、`portfolioRepo` 都已在作用域内）：

```go
	// The assistant proposes; it never writes. Every writer below is the same service
	// the corresponding form calls, so the guards those services carry keep applying.
	assistantService := application.NewAssistantService(application.AssistantServiceArgs{
		Portfolios:      portfolioRepo,
		Watchlists:      watchlistService,
		Alerts:          alertService,
		Router:          ai.NewAssistantRouter(),
		Extractors:      ai.NewAssistantExtractors(),
		Ask:             askService,
		Config:          settingsService,
		Trades:          tradeService,
		BookWriter:      portfolioMgmt,
		WatchlistWriter: watchlistService,
		AlertWriter:     alertService,
	})
```

并在 `RouterArgs` 字面量里加 `AssistantHandler: httpapi.NewAssistantHandler(assistantService),`。

若某个变量名不符（例如 `askService` 实际叫别的），用 `grep -n "askService\|AskHandler:" main.go` 找到真名再填；**不要为此新建一个 service 实例**，助手必须复用同一个。

- [ ] **Step 6: 跑测试确认通过**

Run: `gofmt -w . && $HOME/sdk/go1.24.3/bin/go build ./... && $HOME/sdk/go1.24.3/bin/go test -count=1 -run TestAssistant ./internal/interfaces/http/`
Expected: PASS（8 个用例）

- [ ] **Step 7: 冒烟**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend
$HOME/sdk/go1.24.3/bin/go build -o /tmp/market-assistant . && rm -f /tmp/assistant.db*
(PORT=8898 DB_PATH=/tmp/assistant.db REPORTS_DIR=/tmp/assistant-reports ADMIN_PASSPHRASE=smoke-pass-1 /tmp/market-assistant > /tmp/assistant.log 2>&1 &)
sleep 6
TOKEN=$(curl -s -X POST localhost:8898/api/auth/login -H 'Content-Type: application/json' -d '{"passphrase":"smoke-pass-1"}' | python3 -c "import sys,json; print(json.load(sys.stdin)['token'])")
curl -s -o /dev/null -w "turn (no AI configured) -> %{http_code}\n" -X POST localhost:8898/api/assistant/turn \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"message":"昨天买了 1000 块 110022"}'
pkill -f market-assistant
```
Expected: 一个 4xx/5xx，且 `/tmp/assistant.log` 里**没有 panic**。没配 AI 时报错是对的；这一步验的是接线没崩。

- [ ] **Step 8: 全包回归 + 提交**

Run: `cd /Users/ws.qiu/GolandProjects/personal/market/backend && test -z "$(gofmt -l .)" && $HOME/sdk/go1.24.3/bin/go vet ./... && $HOME/sdk/go1.24.3/bin/go test -count=1 -p 2 ./... 2>&1 | grep -E "^(FAIL|---)"`
Expected: 无输出

```bash
git add backend/internal/interfaces/http/handlers_assistant.go backend/internal/interfaces/http/handlers_assistant_test.go backend/internal/interfaces/http/router.go backend/main.go
git commit -m "feat(assistant): the two endpoints, wired to the services the forms use

Every writer handed to the assistant is the same service the corresponding form calls,
so nothing about it can bypass a guard those services carry.

Turns get their own rate limit, well under the global one. Each is at least two model
calls and the drawer is global, so a stray Enter spends a paid API's quota; a browsing
user never touches the route otherwise. Apply is deliberately outside that limit —
confirming four cards in a row is not abuse.

Problems come back from apply as a 200. Nothing was written, but that is a normal answer
to a proposal the user edited into an invalid state, not a failed request — and the
handler keeps 「你的输入有问题」 apart from 「上游挂了」, which is the distinction the
whole failure taxonomy rests on."
```

---

### Task 8: 前端 API 客户端与会话历史

纯逻辑，先单测。历史只进 localStorage——不落库是设计决定，所以这里就是它的全部存储。

**Files:**
- Create: `frontend/src/lib/assistant-api.ts`
- Create: `frontend/src/lib/assistant-history.ts`
- Test: `frontend/src/lib/assistant-history.test.ts`

**Interfaces:**
- Consumes: `createClient` from `@/lib/http`；`AlertMetric` / `Comparator` / `AlertSeverity` from `@/lib/alert-api`
- Produces:
  - `type ProposalKind = 'add_trade' | 'patch_holdings' | 'watchlist_add' | 'create_alert' | 'import_holdings'`
  - `type Proposal`（与 `domain.Proposal` 的 JSON 一一对应）、`TradeProposal`、`HoldingPatch`、`HoldingsProposal`、`WatchlistProposal`、`AlertRuleDraft`、`AlertProposal`、`ImportProposal`
  - `type AssistantTurnResult = { reply: string; proposals: Proposal[]; task_id?: string }`
  - `type AssistantApplyResult = { applied?: string; problems?: string[] }`
  - `async function assistantTurn(body: { message: string; portfolio_id?: string; history: ChatMessage[] }): Promise<AssistantTurnResult>`
  - `async function assistantApply(proposal: Proposal): Promise<AssistantApplyResult>`
  - `type ChatMessage = { role: 'user' | 'assistant'; content: string }`
  - `const ASSISTANT_HISTORY_TURNS = 6`
  - `function loadHistory(): ChatMessage[]`、`function saveHistory(messages: ChatMessage[]): void`、`function clearHistory(): void`

- [ ] **Step 1: 写失败的测试**

创建 `frontend/src/lib/assistant-history.test.ts`：

```ts
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { ASSISTANT_HISTORY_TURNS, clearHistory, loadHistory, saveHistory } from './assistant-history'

describe('assistant history', () => {
  beforeEach(() => localStorage.clear())
  afterEach(() => localStorage.clear())

  it('round-trips a conversation', () => {
    saveHistory([{ role: 'user', content: '买了 1000 块 110022' }, { role: 'assistant', content: '好' }])
    expect(loadHistory()).toEqual([
      { role: 'user', content: '买了 1000 块 110022' },
      { role: 'assistant', content: '好' },
    ])
  })

  it('starts empty', () => {
    expect(loadHistory()).toEqual([])
  })

  // 会话不落库，所以这里是它的全部存储；无上限地长下去会把 prompt 挤爆，也会把
  // localStorage 填满。
  it('keeps only the last few exchanges', () => {
    const messages = Array.from({ length: ASSISTANT_HISTORY_TURNS * 4 }, (_, i) => ({
      role: (i % 2 === 0 ? 'user' : 'assistant') as const,
      content: `第 ${i} 条`,
    }))
    saveHistory(messages)

    const loaded = loadHistory()
    expect(loaded.length).toBe(ASSISTANT_HISTORY_TURNS * 2)
    // 保留的是最后几轮，不是最前面几轮。
    expect(loaded.at(-1)?.content).toBe(`第 ${messages.length - 1} 条`)
  })

  // 隐私模式下 localStorage 会抛异常。聊天窗口不该因此打不开。
  it('survives unusable storage', () => {
    const original = Storage.prototype.setItem
    Storage.prototype.setItem = () => {
      throw new Error('QuotaExceeded')
    }
    expect(() => saveHistory([{ role: 'user', content: 'x' }])).not.toThrow()
    Storage.prototype.setItem = original
  })

  // 存进去的东西被别的东西改坏了，要当作没有历史，而不是把整个抽屉搞崩。
  it('ignores unreadable stored data', () => {
    localStorage.setItem('assistant-history', 'not json')
    expect(loadHistory()).toEqual([])
  })

  it('ignores stored data of the wrong shape', () => {
    localStorage.setItem('assistant-history', JSON.stringify([{ role: 'system', content: 1 }]))
    expect(loadHistory()).toEqual([])
  })

  it('clears', () => {
    saveHistory([{ role: 'user', content: 'x' }])
    clearHistory()
    expect(loadHistory()).toEqual([])
  })
})
```

- [ ] **Step 2: 跑测试确认失败**

Run: `export PATH=$HOME/.nvm/versions/node/v20.20.0/bin:$PATH && node ./node_modules/.bin/vitest run src/lib/assistant-history.test.ts`
Expected: FAIL，`Failed to resolve import "./assistant-history"`

- [ ] **Step 3: 写历史存储**

创建 `frontend/src/lib/assistant-history.ts`：

```ts
/**
 * The assistant's conversation lives only in this browser.
 *
 * Not persisted server-side on purpose: a chat log would need a retention period, a
 * delete path and a position on whether it belongs in a backup, and none of that buys
 * anything for a drawer whose job is finishing one piece of data entry.
 */
const STORAGE_KEY = 'assistant-history'

/** Kept in step with application.MaxAssistantHistoryTurns. */
export const ASSISTANT_HISTORY_TURNS = 6

export type ChatMessage = { role: 'user' | 'assistant'; content: string }

function isChatMessage(value: unknown): value is ChatMessage {
  if (!value || typeof value !== 'object') return false
  const candidate = value as { role?: unknown; content?: unknown }
  return (
    (candidate.role === 'user' || candidate.role === 'assistant') &&
    typeof candidate.content === 'string'
  )
}

export function loadHistory(): ChatMessage[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw) as unknown
    // Anything else in there was written by something else; treat it as no history
    // rather than letting it break the drawer open.
    if (!Array.isArray(parsed) || !parsed.every(isChatMessage)) return []
    return parsed
  } catch {
    return []
  }
}

export function saveHistory(messages: ChatMessage[]): void {
  // Trimmed here rather than at send time, so the stored copy and the sent copy are
  // the same thing and the drawer never shows more than it would send.
  const kept = messages.slice(-ASSISTANT_HISTORY_TURNS * 2)
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(kept))
  } catch {
    // Private mode or a full quota: the drawer still works, it just forgets.
  }
}

export function clearHistory(): void {
  try {
    localStorage.removeItem(STORAGE_KEY)
  } catch {
    // Nothing to do — the in-memory conversation is the caller's own state.
  }
}
```

- [ ] **Step 4: 写 API 客户端**

创建 `frontend/src/lib/assistant-api.ts`：

```ts
import { createClient } from './http'
import type { AlertMetric, AlertSeverity, Comparator } from './alert-api'
import type { ChatMessage } from './assistant-history'

// A turn is at least two model calls, so it needs more room than the default.
const client = createClient(120_000)

export type ProposalKind =
  | 'add_trade'
  | 'patch_holdings'
  | 'watchlist_add'
  | 'create_alert'
  | 'import_holdings'

export type TradeProposal = {
  code: string
  name?: string
  side: 'buy' | 'sell' | 'dividend'
  trade_date: string
  amount: number
  /** Absent means the share count was not recorded — which is not the same as zero. */
  shares?: number
  fee?: number
  note?: string
}

export type HoldingPatch = {
  code: string
  remove?: boolean
  /** Absent means leave it alone; 0 means change it to zero. */
  amount?: number
  cost_amount?: number
}

export type HoldingsProposal = { patches: HoldingPatch[]; cash_amount?: number }

export type WatchlistProposal = {
  watchlist_id?: string
  name: string
  items: { code: string; note?: string }[]
}

/**
 * Every field domain.AlertRule carries at the proposal boundary, not just the ones
 * the card renders. The proposal is echoed back to apply, so a field named here and
 * dropped there would arrive at ValidateAlertRule as a zero — a cooldown the
 * extractor set would silently become 0 minutes.
 */
export type AlertRuleDraft = {
  name: string
  metric: AlertMetric
  comparator: Comparator
  threshold: number
  code?: string
  severity: AlertSeverity
  enabled: boolean
  portfolio_id?: string
  channels?: string[]
  cooldown_minutes?: number
  /** "HH:MM"; both absent = no quiet window. */
  quiet_from?: string
  quiet_to?: string
}

export type AlertProposal = { rule: AlertRuleDraft }

/** `warnings` is the import preview's own segmented report, passed through verbatim. */
export type ImportProposal = { import_id: string; recognized: number; warnings?: string[] }

/**
 * One write the assistant is asking permission for.
 *
 * Editable before confirming, and echoed back to apply — which revalidates, so a
 * corrected figure is honoured and a bad edit is caught server-side.
 */
export type Proposal = {
  kind: ProposalKind
  summary: string
  /** Empty means the server could not tell which book; the card must ask. */
  portfolio_id?: string
  trade?: TradeProposal
  holdings?: HoldingsProposal
  watchlist?: WatchlistProposal
  alert?: AlertProposal
  import?: ImportProposal
  /** Why this cannot be applied yet, in the domain's own words. */
  problems?: string[]
}

export type AssistantTurnResult = {
  reply: string
  proposals: Proposal[]
  /** Set when the turn started a recognition task; subscribe to the task centre. */
  task_id?: string
}

export type AssistantApplyResult = { applied?: string; problems?: string[] }

export async function assistantTurn(body: {
  message: string
  portfolio_id?: string
  history: ChatMessage[]
}): Promise<AssistantTurnResult> {
  return (await client.post<AssistantTurnResult>('/assistant/turn', body)).data
}

export async function assistantApply(proposal: Proposal): Promise<AssistantApplyResult> {
  return (await client.post<AssistantApplyResult>('/assistant/apply', { proposal })).data
}
```

- [ ] **Step 5: 跑测试确认通过**

Run: `node ./node_modules/.bin/vitest run src/lib/assistant-history.test.ts && node ./node_modules/.bin/tsc -b`
Expected: PASS（7 个用例），tsc 无输出

- [ ] **Step 6: 全量回归 + 提交**

Run: `node ./node_modules/.bin/eslint . && node ./node_modules/.bin/vitest run 2>&1 | tail -3`
Expected: eslint 无输出；测试全绿

```bash
git add frontend/src/lib/assistant-api.ts frontend/src/lib/assistant-history.ts frontend/src/lib/assistant-history.test.ts
git commit -m "feat(assistant): the drawer's api client and its browser-only history

The conversation lives in this browser and nowhere else. Persisting it would need a
retention period, a delete path and a position on whether a chat log belongs in a
backup — none of which buys anything for a drawer whose job is finishing one piece of
data entry.

Trimming happens on save rather than on send, so the stored copy and the sent copy are
the same thing and the drawer never shows more than it would send. Unusable storage
(private mode, a full quota) and stored data of the wrong shape both degrade to no
history rather than to a drawer that will not open.

Two types carry a distinction the UI has to preserve: an absent share count means not
recorded rather than zero, and an absent holdings field means leave it alone while 0
means change it to zero."
```

---

### Task 9: 提案卡片

叶子先行：卡片只吃 props，不知道抽屉存在。这样它能单测，抽屉（Task 10）只负责把它摆进消息流。

这个 task 兑现设计里四条「确认面」的规矩：`summary` 永远在（误分类一眼可见）、有 `problems` 时确认禁用且用 domain 原话、账本不明确时出选择器而不是反问、导入给深链而不是在气泡里重做匹配。

**Files:**
- Create: `frontend/src/components/assistant/fields.tsx`
- Create: `frontend/src/components/assistant/TradeProposalFields.tsx`
- Create: `frontend/src/components/assistant/HoldingsProposalFields.tsx`
- Create: `frontend/src/components/assistant/SimpleProposalFields.tsx`
- Create: `frontend/src/components/assistant/ProposalCard.tsx`
- Test: `frontend/src/components/assistant/ProposalCard.test.tsx`

**Interfaces:**
- Consumes: `Proposal` / `TradeProposal` / `HoldingsProposal` / `HoldingPatch` / `assistantApply` from `@/lib/assistant-api`；`listPortfolios` / `getPortfolio` / `HoldingInput` from `@/lib/portfolio-api`；`METRIC_LABELS` from `@/lib/alert-api`；`comparatorLabel` from `@/lib/alert-preview`；`getApiErrorMessage` from `@/lib/api`；`useConfirm` from `@/components/ui/dialog`；`acceptConfirm` / `rejectConfirm` / `confirmText` from `@/test/confirm`；`Button` / `Input`
- Produces:
  - `function NumField(props: { label: string; value: number | undefined; placeholder?: string; onChange: (next: number | undefined) => void })`
  - `function TradeProposalFields(props: { trade: TradeProposal; onChange: (next: TradeProposal) => void })`
  - `function HoldingsProposalFields(props: { holdings: HoldingsProposal; current?: HoldingInput[]; onChange: (next: HoldingsProposal) => void })`
  - `function SimpleProposalFields(props: { proposal: Proposal; onChange: (next: Proposal) => void })`
  - `function ProposalCard(props: { proposal: Proposal; onApplied?: (message: string) => void })`

- [ ] **Step 1: 写失败的测试**

创建 `frontend/src/components/assistant/ProposalCard.test.tsx`：

```tsx
import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { acceptConfirm, confirmText, rejectConfirm } from '@/test/confirm'

vi.mock('@/lib/assistant-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/assistant-api')>('@/lib/assistant-api')
  return { ...actual, assistantApply: vi.fn() }
})
vi.mock('@/lib/portfolio-api', () => ({ listPortfolios: vi.fn(), getPortfolio: vi.fn() }))

import { ProposalCard } from './ProposalCard'
import { assistantApply, type Proposal } from '@/lib/assistant-api'
import { getPortfolio, listPortfolios } from '@/lib/portfolio-api'

const mockedApply = vi.mocked(assistantApply)
const mockedList = vi.mocked(listPortfolios)
const mockedGet = vi.mocked(getPortfolio)

function tradeProposal(overrides: Partial<Proposal> = {}): Proposal {
  return {
    kind: 'add_trade',
    summary: '我理解成：记一笔流水',
    portfolio_id: 'p1',
    trade: { code: '110022', side: 'buy', trade_date: '2026-08-19', amount: 10050 },
    ...overrides,
  }
}

function renderCard(proposal: Proposal, onApplied?: (m: string) => void) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const invalidate = vi.spyOn(qc, 'invalidateQueries')
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter>
        <ProposalCard proposal={proposal} onApplied={onApplied} />
      </MemoryRouter>
    </QueryClientProvider>,
  )
  return { invalidate }
}

describe('ProposalCard', () => {
  afterEach(() => {
    cleanup()
    mockedApply.mockReset()
    mockedList.mockReset()
    mockedGet.mockReset()
  })

  // 分错意图的代价全靠这一行吃掉：读歪了，卡片自己写着读歪成了什么。
  it('always says what the app understood', () => {
    renderCard(tradeProposal())
    expect(screen.getByText('我理解成：记一笔流水')).toBeTruthy()
  })

  // 模型把 10500 认成 10050，用户直接在卡片里改，不用退回填表单。
  it('sends the edited figure, not the proposed one', async () => {
    mockedApply.mockResolvedValueOnce({ applied: '已记一笔流水' })
    renderCard(tradeProposal())

    const amount = screen.getByLabelText('金额')
    await userEvent.clear(amount)
    await userEvent.type(amount, '10500')
    await userEvent.click(screen.getByRole('button', { name: '确认' }))

    await waitFor(() => expect(mockedApply).toHaveBeenCalledTimes(1))
    expect(mockedApply.mock.calls[0][0].trade?.amount).toBe(10500)
  })

  // problems 用 domain 原话，且在改对之前按钮是死的。
  it('shows the domain wording and refuses to confirm until it is fixed', async () => {
    renderCard(tradeProposal({ problems: ['金额必须大于 0'], trade: { code: '110022', side: 'buy', trade_date: '2026-08-19', amount: 0 } }))

    expect(screen.getByText('金额必须大于 0')).toBeTruthy()
    expect(screen.getByRole('button', { name: '确认' })).toBeDisabled()

    // 一改就说明这条 problem 描述的是旧值；apply 会重新校验，所以这里不用自己判。
    await userEvent.type(screen.getByLabelText('金额'), '1000')
    expect(screen.getByRole('button', { name: '确认' })).toBeEnabled()
    expect(screen.queryByText('金额必须大于 0')).toBeNull()
  })

  // 服务端 200 带 problems：什么都没写，不能显示成写成功了。
  it('treats problems from apply as not applied', async () => {
    mockedApply.mockResolvedValueOnce({ problems: ['这本账里没有 110022 这一行'] })
    const onApplied = vi.fn()
    renderCard(tradeProposal(), onApplied)

    await userEvent.click(screen.getByRole('button', { name: '确认' }))

    expect(await screen.findByText('这本账里没有 110022 这一行')).toBeTruthy()
    expect(onApplied).not.toHaveBeenCalled()
  })

  it('reports what it did and refreshes the pages that show it', async () => {
    mockedApply.mockResolvedValueOnce({ applied: '已记一笔流水' })
    const onApplied = vi.fn()
    const { invalidate } = renderCard(tradeProposal(), onApplied)

    await userEvent.click(screen.getByRole('button', { name: '确认' }))

    await waitFor(() => expect(onApplied).toHaveBeenCalledWith('已记一笔流水'))
    const keys = invalidate.mock.calls.map((call) => JSON.stringify(call[0]?.queryKey))
    expect(keys).toContain(JSON.stringify(['trades']))
    expect(keys).toContain(JSON.stringify(['portfolios']))
  })

  // 模型猜错账本会把钱记到别人身上；选择器不会。
  it('asks which book instead of guessing, and will not confirm until told', async () => {
    mockedList.mockResolvedValueOnce([
      { id: 'p1', name: '主组合', description: '', cash_amount: 0, risk_profile: 'balanced', holdings_count: 1, invested_amount: 1, holdings: [], created_at: 1, updated_at: 1 },
      { id: 'p2', name: '已退休的', description: '', cash_amount: 0, risk_profile: 'balanced', holdings_count: 0, invested_amount: 0, holdings: [], archived_at: '2026-01-01', created_at: 1, updated_at: 1 },
    ])
    mockedApply.mockResolvedValueOnce({ applied: '已记一笔流水' })
    renderCard(tradeProposal({ portfolio_id: '' }))

    expect(screen.getByRole('button', { name: '确认' })).toBeDisabled()
    // 等的是「出现了」，不是「不存在」：对 null 的断言会立刻通过，等于没等。
    expect(await screen.findByRole('option', { name: '主组合' })).toBeTruthy()
    // 归档的账本不进选项：往退休的账里记钱正是首页那条警告在说的事。
    expect(screen.queryByRole('option', { name: '已退休的' })).toBeNull()

    await userEvent.selectOptions(screen.getByLabelText('加进哪本账'), 'p1')
    await userEvent.click(screen.getByRole('button', { name: '确认' }))

    await waitFor(() => expect(mockedApply).toHaveBeenCalledTimes(1))
    expect(mockedApply.mock.calls[0][0].portfolio_id).toBe('p1')
  })

  // 「现在多少」现读当前账本；读不到就是读不到，不能拿 0 顶上。
  it('shows what a holdings change is changing from, and a dash when the book is unread', async () => {
    mockedGet.mockRejectedValueOnce(new Error('offline'))
    renderCard({
      kind: 'patch_holdings',
      summary: '我理解成：改持仓里的数',
      portfolio_id: 'p1',
      holdings: { patches: [{ code: '110022', amount: 8000 }] },
    })
    expect(await screen.findByText('现在 —')).toBeTruthy()

    cleanup()
    mockedGet.mockResolvedValueOnce({
      id: 'p1', name: '主组合', description: '', cash_amount: 0, risk_profile: 'balanced',
      holdings: [{ code: '110022', amount: 6000 }], created_at: '', updated_at: '',
    })
    renderCard({
      kind: 'patch_holdings',
      summary: '我理解成：改持仓里的数',
      portfolio_id: 'p1',
      holdings: { patches: [{ code: '110022', amount: 8000 }] },
    })
    expect(await screen.findByText('现在 6000.00')).toBeTruthy()
  })

  // 名称→代码的匹配有候选、有置信度、能手填，气泡里重做一遍只会更差。
  it('hands a screenshot import off to the preview instead of confirming inline', () => {
    renderCard({
      kind: 'import_holdings',
      summary: '我理解成：持仓截图',
      import: { import_id: 'imp1', recognized: 12, warnings: ['第 3、7 段没认出来'] },
    })

    expect(screen.getByText('认出 12 个持仓')).toBeTruthy()
    // 分段报告用导入预览自己的原话，不在这里另算一个数。
    expect(screen.getByText('第 3、7 段没认出来')).toBeTruthy()
    expect(screen.getByRole('link', { name: '去导入预览确认' })).toHaveAttribute(
      'href',
      '/portfolios/new?import=imp1',
    )
    // 深链就是确认面；这里再放一个「确认」按钮等于两条写入路径。
    expect(screen.queryByRole('button', { name: '确认' })).toBeNull()
  })

  // 删一行没有 undo，所以卡片上的确认之上再叠一层——和流水表格里删一条一样。
  it('asks again before removing a row, and honours a cancel', async () => {
    mockedGet.mockResolvedValue({
      id: 'p1', name: '主组合', description: '', cash_amount: 0, risk_profile: 'balanced',
      holdings: [{ code: '110022', amount: 6000 }], created_at: '', updated_at: '',
    })
    mockedApply.mockResolvedValue({ applied: '已改持仓' })
    renderCard({
      kind: 'patch_holdings',
      summary: '我理解成：改持仓里的数',
      portfolio_id: 'p1',
      holdings: { patches: [{ code: '110022', remove: true }] },
    })

    await userEvent.click(screen.getByRole('button', { name: '确认' }))
    expect(confirmText()).toContain('110022')
    rejectConfirm()
    await waitFor(() => expect(mockedApply).not.toHaveBeenCalled())

    await userEvent.click(screen.getByRole('button', { name: '确认' }))
    acceptConfirm()
    await waitFor(() => expect(mockedApply).toHaveBeenCalledTimes(1))
  })

  // 只改个数不该多问一遍：每次都问等于没问。
  it('does not ask twice for a change that only edits a figure', async () => {
    mockedGet.mockResolvedValue({
      id: 'p1', name: '主组合', description: '', cash_amount: 0, risk_profile: 'balanced',
      holdings: [{ code: '110022', amount: 6000 }], created_at: '', updated_at: '',
    })
    mockedApply.mockResolvedValueOnce({ applied: '已改持仓' })
    renderCard({
      kind: 'patch_holdings',
      summary: '我理解成：改持仓里的数',
      portfolio_id: 'p1',
      holdings: { patches: [{ code: '110022', amount: 8000 }] },
    })

    await userEvent.click(screen.getByRole('button', { name: '确认' }))
    await waitFor(() => expect(mockedApply).toHaveBeenCalledTimes(1))
    expect(screen.queryByRole('dialog')).toBeNull()
  })
})
```

- [ ] **Step 2: 跑测试确认失败**

Run: `export PATH=$HOME/.nvm/versions/node/v20.20.0/bin:$PATH && node ./node_modules/.bin/vitest run src/components/assistant/ProposalCard.test.tsx`
Expected: FAIL，`Failed to resolve import "./ProposalCard"`

- [ ] **Step 3: 写 `NumField`**

创建 `frontend/src/components/assistant/fields.tsx`：

```tsx
import { useState } from 'react'
import { Input } from '@/components/ui/input'

/** Parses a field that may legitimately be blank. */
function numberOrUndefined(raw: string): number | undefined {
  const trimmed = raw.trim()
  if (trimmed === '') return undefined
  const parsed = Number(trimmed)
  return Number.isFinite(parsed) ? parsed : undefined
}

/**
 * A number input that keeps 「没说」 apart from 0.
 *
 * The text is held locally rather than rendered back from the number, because
 * parsing every keystroke and re-rendering the result eats a half-typed "105." and
 * makes the field impossible to type a decimal into.
 */
export function NumField({
  label,
  value,
  placeholder,
  onChange,
}: {
  label: string
  value: number | undefined
  placeholder?: string
  onChange: (next: number | undefined) => void
}) {
  const [text, setText] = useState(value === undefined ? '' : String(value))
  return (
    <label className="block text-xs text-muted-foreground">
      {label}
      <Input
        aria-label={label}
        className="mt-1"
        inputMode="decimal"
        placeholder={placeholder}
        value={text}
        onChange={(event) => {
          setText(event.target.value)
          onChange(numberOrUndefined(event.target.value))
        }}
      />
    </label>
  )
}
```

- [ ] **Step 4: 写三个字段组件**

创建 `frontend/src/components/assistant/TradeProposalFields.tsx`：

```tsx
import { Input } from '@/components/ui/input'
import type { TradeProposal } from '@/lib/assistant-api'
import { NumField } from './fields'

const SIDE_LABEL: Record<TradeProposal['side'], string> = {
  buy: '买入',
  sell: '卖出',
  dividend: '分红',
}

const SIDES = Object.keys(SIDE_LABEL) as TradeProposal['side'][]

export function TradeProposalFields({
  trade,
  onChange,
}: {
  trade: TradeProposal
  onChange: (next: TradeProposal) => void
}) {
  const set = (patch: Partial<TradeProposal>) => onChange({ ...trade, ...patch })
  return (
    <div className="grid grid-cols-2 gap-2">
      <label className="block text-xs text-muted-foreground">
        代码
        <Input
          aria-label="代码"
          className="mt-1"
          value={trade.code}
          onChange={(event) => set({ code: event.target.value.trim().toUpperCase() })}
        />
      </label>
      <label className="block text-xs text-muted-foreground">
        方向
        <select
          aria-label="方向"
          className="mt-1 block h-9 w-full rounded-md border border-input bg-background px-2 text-sm"
          value={trade.side}
          onChange={(event) => set({ side: event.target.value as TradeProposal['side'] })}
        >
          {SIDES.map((side) => <option key={side} value={side}>{SIDE_LABEL[side]}</option>)}
        </select>
      </label>
      <label className="block text-xs text-muted-foreground">
        日期
        <Input
          aria-label="日期"
          className="mt-1"
          placeholder="YYYY-MM-DD"
          value={trade.trade_date}
          onChange={(event) => set({ trade_date: event.target.value.trim() })}
        />
      </label>
      <NumField label="金额" value={trade.amount} onChange={(amount) => set({ amount: amount ?? 0 })} />
      {/* 留空不是 0：账本把「没记份额」当未知处理，填 0 会变成真的 0 份。 */}
      <NumField label="份额" value={trade.shares} placeholder="没记就留空" onChange={(shares) => set({ shares })} />
      <NumField label="费用" value={trade.fee} placeholder="没有就留空" onChange={(fee) => set({ fee })} />
      <label className="col-span-2 block text-xs text-muted-foreground">
        名称
        <Input
          aria-label="名称"
          className="mt-1"
          placeholder="选填"
          value={trade.name ?? ''}
          onChange={(event) => set({ name: event.target.value })}
        />
      </label>
      <label className="col-span-2 block text-xs text-muted-foreground">
        备注
        <Input
          aria-label="备注"
          className="mt-1"
          placeholder="选填"
          value={trade.note ?? ''}
          onChange={(event) => set({ note: event.target.value })}
        />
      </label>
    </div>
  )
}
```

创建 `frontend/src/components/assistant/HoldingsProposalFields.tsx`：

```tsx
import { Button } from '@/components/ui/button'
import type { HoldingPatch, HoldingsProposal } from '@/lib/assistant-api'
import type { HoldingInput } from '@/lib/portfolio-api'
import { NumField } from './fields'

type Props = {
  holdings: HoldingsProposal
  /** The book as it stands. undefined means it has not been read — not that it is empty. */
  current?: HoldingInput[]
  onChange: (next: HoldingsProposal) => void
}

export function HoldingsProposalFields({ holdings, current, onChange }: Props) {
  // Read from the book now rather than frozen into the proposal at turn time: this
  // card may have sat in the drawer for ten minutes, and the user may well have
  // edited the row in the form meanwhile. An em dash when the book could not be
  // read, never a 0 — a 0 here would read as "the row is empty".
  const before = (code: string): string => {
    if (!current) return '—'
    const row = current.find((holding) => holding.code === code)
    return row ? row.amount.toFixed(2) : '不在账本里'
  }

  const setPatch = (idx: number, patch: Partial<HoldingPatch>) =>
    onChange({
      ...holdings,
      patches: holdings.patches.map((row, rowIdx) => (rowIdx === idx ? { ...row, ...patch } : row)),
    })

  const dropPatch = (idx: number) =>
    onChange({ ...holdings, patches: holdings.patches.filter((_, rowIdx) => rowIdx !== idx) })

  return (
    <div className="space-y-2">
      {holdings.patches.map((patch, idx) => (
        <div key={patch.code} className="space-y-1 rounded-md border border-border p-2">
          <div className="flex items-center justify-between gap-2">
            <span className="text-sm font-medium">{patch.code}</span>
            <Button type="button" variant="ghost" size="sm" onClick={() => dropPatch(idx)}>
              不改这行
            </Button>
          </div>
          <p className="text-xs text-muted-foreground">现在 {before(patch.code)}</p>
          {patch.remove ? (
            <p className="text-xs text-destructive">要删掉这一行</p>
          ) : (
            <div className="grid grid-cols-2 gap-2">
              <NumField
                label={`${patch.code} 改成`}
                value={patch.amount}
                placeholder="不改就留空"
                onChange={(amount) => setPatch(idx, { amount })}
              />
              <NumField
                label={`${patch.code} 成本`}
                value={patch.cost_amount}
                placeholder="不改就留空"
                onChange={(cost_amount) => setPatch(idx, { cost_amount })}
              />
            </div>
          )}
        </div>
      ))}
      {holdings.patches.length === 0 && holdings.cash_amount === undefined && (
        <p className="text-xs text-destructive">一行都不剩了，这条提案没有内容可写</p>
      )}
      {holdings.cash_amount !== undefined && (
        <NumField
          label="现金改成"
          value={holdings.cash_amount}
          onChange={(cash_amount) => onChange({ ...holdings, cash_amount })}
        />
      )}
    </div>
  )
}
```

创建 `frontend/src/components/assistant/SimpleProposalFields.tsx`：

```tsx
import { Link } from 'react-router-dom'
import { Input } from '@/components/ui/input'
import { METRIC_LABELS } from '@/lib/alert-api'
import { comparatorLabel } from '@/lib/alert-preview'
import type { Proposal } from '@/lib/assistant-api'
import { NumField } from './fields'

/**
 * The three kinds whose payload is small enough to read at a glance: a watchlist,
 * an alert rule, and a screenshot import that hands off to the preview.
 */
export function SimpleProposalFields({
  proposal,
  onChange,
}: {
  proposal: Proposal
  onChange: (next: Proposal) => void
}) {
  if (proposal.kind === 'watchlist_add' && proposal.watchlist) {
    const list = proposal.watchlist
    return (
      <div className="space-y-2">
        <label className="block text-xs text-muted-foreground">
          名单名字
          <Input
            aria-label="名单名字"
            className="mt-1"
            value={list.name}
            onChange={(event) => onChange({ ...proposal, watchlist: { ...list, name: event.target.value } })}
          />
        </label>
        <ul className="space-y-1">
          {list.items.map((item, idx) => (
            <li key={item.code} className="flex items-center gap-2 text-sm">
              <span className="font-mono">{item.code}</span>
              {item.note ? <span className="text-xs text-muted-foreground">{item.note}</span> : null}
              <button
                type="button"
                className="ml-auto text-xs text-muted-foreground underline"
                onClick={() =>
                  onChange({
                    ...proposal,
                    watchlist: { ...list, items: list.items.filter((_, itemIdx) => itemIdx !== idx) },
                  })
                }
              >
                去掉 {item.code}
              </button>
            </li>
          ))}
        </ul>
        {list.items.length === 0 && (
          <p className="text-xs text-destructive">一个都不剩了，这条提案没有内容可写</p>
        )}
      </div>
    )
  }

  if (proposal.kind === 'create_alert' && proposal.alert) {
    const rule = proposal.alert.rule
    return (
      <div className="space-y-2">
        <label className="block text-xs text-muted-foreground">
          规则名字
          <Input
            aria-label="规则名字"
            className="mt-1"
            value={rule.name}
            onChange={(event) =>
              onChange({ ...proposal, alert: { rule: { ...rule, name: event.target.value } } })
            }
          />
        </label>
        {/* 同一套指标措辞和告警表单共用，省得两处各说一套。 */}
        <p className="text-sm">
          {METRIC_LABELS[rule.metric]} {comparatorLabel(rule.metric, rule.comparator)}
        </p>
        <NumField
          label="阈值"
          value={rule.threshold}
          onChange={(threshold) =>
            onChange({ ...proposal, alert: { rule: { ...rule, threshold: threshold ?? 0 } } })
          }
        />
        {rule.code ? <p className="text-xs text-muted-foreground">标的 {rule.code}</p> : null}
      </div>
    )
  }

  if (proposal.kind === 'import_holdings' && proposal.import) {
    const info = proposal.import
    // Name-to-code matching has candidates, confidence and a manual override. Redoing
    // that in a chat bubble would be a worse copy of a UI that already works, so the
    // card sends the user there instead of confirming anything itself.
    const target = proposal.portfolio_id
      ? `/portfolios/${proposal.portfolio_id}/edit?import=${encodeURIComponent(info.import_id)}`
      : `/portfolios/new?import=${encodeURIComponent(info.import_id)}`
    return (
      <div className="space-y-1">
        <p className="text-sm">认出 {info.recognized} 个持仓</p>
        {/* The preview's own words. It already reports which slices it could not read;
            a second count computed here would be a second answer to one question. */}
        {info.warnings?.map((warning) => (
          <p key={warning} className="text-xs text-amber-600">{warning}</p>
        ))}
        <Link to={target} className="text-sm underline">去导入预览确认</Link>
      </div>
    )
  }

  return <p className="text-xs text-destructive">这条提案没有可以显示的内容</p>
}
```

- [ ] **Step 5: 写卡片**

创建 `frontend/src/components/assistant/ProposalCard.tsx`：

```tsx
import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { useConfirm } from '@/components/ui/dialog'
import { getApiErrorMessage } from '@/lib/api'
import { assistantApply, type Proposal } from '@/lib/assistant-api'
import { getPortfolio, listPortfolios } from '@/lib/portfolio-api'
import { HoldingsProposalFields } from './HoldingsProposalFields'
import { SimpleProposalFields } from './SimpleProposalFields'
import { TradeProposalFields } from './TradeProposalFields'

const KIND_LABEL: Record<Proposal['kind'], string> = {
  add_trade: '记一笔流水',
  patch_holdings: '改持仓里的数',
  watchlist_add: '加进观察名单',
  create_alert: '建一条告警规则',
  import_holdings: '从截图导入持仓',
}

/** Which kinds are meaningless without a book. A watchlist is account-wide. */
function needsBook(kind: Proposal['kind']): boolean {
  return kind === 'add_trade' || kind === 'patch_holdings'
}

// The same keys the corresponding forms invalidate. The assistant writes through
// those services, so it has to refresh the same screens.
const INVALIDATED = [['portfolio'], ['portfolios'], ['overview'], ['trades']]

/**
 * One proposal, editable, with a single confirm.
 *
 * Inline rather than a modal: the conversation has to stay scrollable, and a card
 * that has already been applied should still be readable afterwards.
 */
export function ProposalCard({
  proposal,
  onApplied,
}: {
  proposal: Proposal
  onApplied?: (message: string) => void
}) {
  const [draft, setDraft] = useState<Proposal>(proposal)
  const [problems, setProblems] = useState<string[]>(proposal.problems ?? [])
  const [done, setDone] = useState('')
  const [error, setError] = useState('')
  const queryClient = useQueryClient()
  const { confirm, confirmDialog } = useConfirm()

  // Asked once, from the proposal as it arrived: the picker must not vanish the
  // moment a book is chosen, or there is no way to change the answer.
  const mustAsk = needsBook(proposal.kind) && !proposal.portfolio_id

  const books = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios, enabled: mustAsk })
  const book = useQuery({
    queryKey: ['portfolio', draft.portfolio_id],
    queryFn: () => getPortfolio(draft.portfolio_id ?? ''),
    enabled: draft.kind === 'patch_holdings' && !!draft.portfolio_id,
  })

  // An edit answers whatever problem described the old value, so it stops blocking
  // the button. Apply revalidates, which is where a bad edit gets caught — guessing
  // at it here would mean reimplementing the domain rules in the browser.
  const edit = (next: Proposal) => {
    setDraft(next)
    setProblems([])
    setError('')
  }

  const apply = useMutation({
    mutationFn: () => assistantApply(draft),
    onSuccess: (result) => {
      if (result.problems?.length) {
        // A 200 with problems means nothing was written. Showing it as success would
        // be the worst possible lie for a write.
        setProblems(result.problems)
        return
      }
      const message = result.applied ?? '已写入'
      setDone(message)
      for (const queryKey of INVALIDATED) void queryClient.invalidateQueries({ queryKey })
      onApplied?.(message)
    },
    onError: (err) => setError(getApiErrorMessage(err)),
  })

  const blocked =
    apply.isPending || problems.length > 0 || (needsBook(draft.kind) && !draft.portfolio_id)

  // Rows the draft would delete. Editing a figure is recoverable — the old value is
  // still on screen — but a dropped row is gone, so it gets the same second question
  // the trades table asks before deleting one.
  const removals = draft.holdings?.patches.filter((patch) => patch.remove).map((patch) => patch.code) ?? []

  const requestApply = async () => {
    if (removals.length > 0) {
      const agreed = await confirm({
        title: `确认删掉 ${removals.join('、')} 这 ${removals.length} 行？`,
        description: '删掉的持仓行不能撤销。历史流水不受影响。',
        confirmLabel: '删掉',
        destructive: true,
      })
      if (!agreed) return
    }
    apply.mutate()
  }

  return (
    <div className="space-y-3 rounded-lg border border-border bg-muted/30 p-3">
      <div>
        <p className="text-xs font-medium text-muted-foreground">{KIND_LABEL[draft.kind]}</p>
        {/* Always on the card: this is what makes a misread visible before it is a
            wrong write, and it costs one glance. */}
        <p className="text-sm font-medium text-foreground">{draft.summary}</p>
      </div>

      {draft.kind === 'add_trade' && draft.trade ? (
        <TradeProposalFields trade={draft.trade} onChange={(trade) => edit({ ...draft, trade })} />
      ) : null}
      {draft.kind === 'patch_holdings' && draft.holdings ? (
        <HoldingsProposalFields
          holdings={draft.holdings}
          current={book.data?.holdings}
          onChange={(holdings) => edit({ ...draft, holdings })}
        />
      ) : null}
      {draft.kind === 'watchlist_add' || draft.kind === 'create_alert' || draft.kind === 'import_holdings' ? (
        <SimpleProposalFields proposal={draft} onChange={edit} />
      ) : null}

      {mustAsk && (
        <label className="block text-xs text-muted-foreground">
          加进哪本账
          <select
            aria-label="加进哪本账"
            className="mt-1 block h-9 w-full rounded-md border border-input bg-background px-2 text-sm"
            value={draft.portfolio_id ?? ''}
            onChange={(event) => edit({ ...draft, portfolio_id: event.target.value })}
          >
            <option value="">请选择</option>
            {/* An archived book is out of every holdings figure the app shows, so
                writing into one is exactly the mistake the dashboard warns about. */}
            {(books.data ?? [])
              .filter((candidate) => !candidate.archived_at)
              .map((candidate) => (
                <option key={candidate.id} value={candidate.id}>{candidate.name}</option>
              ))}
          </select>
        </label>
      )}

      {problems.length > 0 && (
        <ul role="status" className="space-y-1 rounded-md border border-destructive/30 bg-destructive/5 p-2">
          {problems.map((problem) => (
            <li key={problem} className="text-xs text-destructive">{problem}</li>
          ))}
        </ul>
      )}
      {error && <p className="text-xs text-destructive">{error}</p>}

      {/* An import has no confirm: the deep link is its confirmation face, and a
          button here would be a second write path to the same thing. */}
      {draft.kind === 'import_holdings' ? null : done ? (
        <p className="text-xs font-medium text-emerald-600">{done}</p>
      ) : (
        <Button type="button" size="sm" disabled={blocked} onClick={() => void requestApply()}>
          {apply.isPending ? '写入中…' : '确认'}
        </Button>
      )}
      {confirmDialog}
    </div>
  )
}
```

- [ ] **Step 6: 跑测试确认通过**

Run: `node ./node_modules/.bin/vitest run src/components/assistant/ProposalCard.test.tsx && node ./node_modules/.bin/tsc -b`
Expected: PASS（10 个用例），tsc 无输出

- [ ] **Step 7: 全量回归 + 提交**

Run: `node ./node_modules/.bin/eslint . && node ./node_modules/.bin/vitest run > /tmp/fe-t9.log 2>&1; echo "EXIT=$?"; grep -E "Tests|Test Files" /tmp/fe-t9.log`
Expected: eslint 无输出；`EXIT=0`

（不要用 `| tail`：管道会把退出码换成 `tail` 的，真失败会看起来像 `EXIT=0`。）

```bash
git add frontend/src/components/assistant/
git commit -m "feat(assistant): editable proposal cards, with a confirm that can be refused

Every card says what the app understood it to be. That one line is what makes a
misclassification cost a glance instead of a wrong write: reading 「改一下金额」 as a
trade produces a card that is visibly not what was asked, and an unconfirmed card
writes nothing.

Problems are shown in the domain's own words and disable the confirm. An edit clears
them, because they described the old value — apply revalidates server-side, so a bad
edit is caught there rather than guessed at in the browser, and the domain rules are
not reimplemented here.

A holdings change reads 「现在多少」 from the book at render time rather than from a
value frozen into the proposal, and shows an em dash when the book could not be read:
a 0 there would read as an empty row. When the book is ambiguous the card asks with a
picker instead of letting a model guess which account the money belongs to, and
archived books are not offered. A screenshot import gets a deep link rather than a
confirm — the name-to-code matching has candidates, confidence and a manual override,
and a second write path to it would be a worse copy of a UI that works."
```

---

### Task 10: 抽屉外壳与挂载

把 Task 9 的卡片摆进一条消息流，接上历史，挂到全局。**这个 task 的重点是失败措辞**：provider 宕机不能说成「没听懂」，否则用户会以为是自己表达不清，然后一遍遍改措辞。

**Files:**
- Create: `frontend/src/lib/assistant-open.ts`
- Create: `frontend/src/components/assistant/AssistantDrawer.tsx`
- Create: `frontend/src/components/assistant/AssistantDrawer.test.tsx`
- Modify: `frontend/src/layouts/AppLayout.tsx`

**Interfaces:**
- Consumes: `assistantTurn` / `Proposal` from `@/lib/assistant-api`；`loadHistory` / `saveHistory` / `clearHistory` / `ChatMessage` from `@/lib/assistant-history`；`ProposalCard`；`AIDisclaimer`；`getMyAIModel` from `@/lib/me-api`；`useAuth` from `@/components/auth-context`；`Sheet` / `SheetContent` / `SheetTitle`；`Button`；`Input`；`getApiErrorMessage`
- Produces:
  - `const OPEN_ASSISTANT = 'open-assistant'`、`function openAssistant(): void`
  - `function AssistantDrawer(): JSX.Element`

- [ ] **Step 1: 写失败的测试**

创建 `frontend/src/components/assistant/AssistantDrawer.test.tsx`：

```tsx
import { afterEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'

vi.mock('@/lib/assistant-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/assistant-api')>('@/lib/assistant-api')
  return { ...actual, assistantTurn: vi.fn(), assistantApply: vi.fn() }
})
vi.mock('@/lib/me-api', () => ({ getMyAIModel: vi.fn() }))
vi.mock('@/lib/portfolio-api', () => ({ listPortfolios: vi.fn(), getPortfolio: vi.fn() }))
vi.mock('@/components/auth-context', () => ({ useAuth: () => ({ user: { role: 'admin' }, status: 'authenticated' }) }))

import { AssistantDrawer } from './AssistantDrawer'
import { openAssistant } from '@/lib/assistant-open'
import { assistantTurn } from '@/lib/assistant-api'
import { getMyAIModel } from '@/lib/me-api'

const mockedTurn = vi.mocked(assistantTurn)
const mockedModel = vi.mocked(getMyAIModel)

function renderDrawer(path = '/dashboard') {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <AssistantDrawer />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

async function open() {
  await act(async () => {
    openAssistant()
  })
}

describe('AssistantDrawer', () => {
  afterEach(() => {
    cleanup()
    localStorage.clear()
    mockedTurn.mockReset()
    mockedModel.mockReset()
  })

  it('stays shut until something opens it', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    renderDrawer()
    expect(screen.queryByLabelText('跟助手说')).toBeNull()

    await open()
    expect(await screen.findByLabelText('跟助手说')).toBeTruthy()
  })

  // 当前在看哪本账是「加进哪本账」最好的线索，所以要跟着消息一起送上去。
  it('tells the server which book the user is looking at', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedTurn.mockResolvedValueOnce({ reply: '好', proposals: [] })
    renderDrawer('/portfolios/p1')
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '昨天买了 1000 块 110022')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))

    await waitFor(() => expect(mockedTurn).toHaveBeenCalledTimes(1))
    expect(mockedTurn.mock.calls[0][0].portfolio_id).toBe('p1')
    // 第一句话不该同时出现在 message 和 history 里。
    expect(mockedTurn.mock.calls[0][0].history).toEqual([])
  })

  // /portfolios/new 是新建表单，不是一本账。
  it('does not mistake the create form for a book', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedTurn.mockResolvedValueOnce({ reply: '好', proposals: [] })
    renderDrawer('/portfolios/new')
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '记一笔')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))

    await waitFor(() => expect(mockedTurn).toHaveBeenCalledTimes(1))
    expect(mockedTurn.mock.calls[0][0].portfolio_id).toBeUndefined()
  })

  it('renders the reply and any proposal it came with', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedTurn.mockResolvedValueOnce({
      reply: '这样理解对吗',
      proposals: [{
        kind: 'add_trade',
        summary: '我理解成：记一笔流水',
        portfolio_id: 'p1',
        trade: { code: '110022', side: 'buy', trade_date: '2026-08-19', amount: 1000 },
      }],
    })
    renderDrawer('/portfolios/p1')
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '买了 1000 块 110022')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))

    expect(await screen.findByText('这样理解对吗')).toBeTruthy()
    expect(screen.getByText('我理解成：记一笔流水')).toBeTruthy()
    expect(screen.getByRole('button', { name: '确认' })).toBeTruthy()
  })

  // provider 挂了说成「没听懂」，用户会一遍遍改措辞去修一个不在他那边的问题。
  it('says the model could not be reached, not that it did not understand', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedTurn.mockRejectedValueOnce(new Error('upstream down'))
    renderDrawer()
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '记一笔')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))

    expect(await screen.findByText(/AI 没连上/)).toBeTruthy()
    expect(screen.queryByText(/没听懂/)).toBeNull()

    mockedTurn.mockResolvedValueOnce({ reply: '好了', proposals: [] })
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByText('好了')).toBeTruthy()
    // 重试送的是原来那句话，不是一个空消息。
    expect(mockedTurn.mock.calls[1][0].message).toBe('记一笔')
  })

  it('says so when there is no AI configured, and does not let a turn be sent', async () => {
    mockedModel.mockResolvedValue({ provider: '', model_label: '', ready: false })
    renderDrawer()
    await open()

    expect(await screen.findByText(/尚未配置 AI/)).toBeTruthy()
    expect(screen.getByRole('button', { name: '发送' })).toBeDisabled()
    expect(mockedTurn).not.toHaveBeenCalled()
  })

  it('remembers the conversation across a remount and can forget it', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedTurn.mockResolvedValueOnce({ reply: '记住了', proposals: [] })
    renderDrawer()
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '你好')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))
    expect(await screen.findByText('记住了')).toBeTruthy()

    cleanup()
    renderDrawer()
    await open()
    expect(await screen.findByText('记住了')).toBeTruthy()

    await userEvent.click(screen.getByRole('button', { name: '清空对话' }))
    expect(screen.queryByText('记住了')).toBeNull()

    cleanup()
    renderDrawer()
    await open()
    await waitFor(() => expect(screen.queryByText('记住了')).toBeNull())
  })
})
```

- [ ] **Step 2: 跑测试确认失败**

Run: `export PATH=$HOME/.nvm/versions/node/v20.20.0/bin:$PATH && node ./node_modules/.bin/vitest run src/components/assistant/AssistantDrawer.test.tsx`
Expected: FAIL，`Failed to resolve import "./AssistantDrawer"`

- [ ] **Step 3: 写打开抽屉的事件**

创建 `frontend/src/lib/assistant-open.ts`：

```ts
/**
 * How the header button reaches the drawer.
 *
 * A window event rather than a prop or a context, for the same reason the command
 * palette uses one: the drawer is mounted once at the root of AppLayout while the
 * trigger lives in a sibling subtree. Its own file so AssistantDrawer.tsx keeps
 * exporting only a component.
 */
export const OPEN_ASSISTANT = 'open-assistant'

export function openAssistant(): void {
  window.dispatchEvent(new Event(OPEN_ASSISTANT))
}
```

- [ ] **Step 4: 写抽屉**

创建 `frontend/src/components/assistant/AssistantDrawer.tsx`：

```tsx
import { useEffect, useState } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Send } from 'lucide-react'
import { useAuth } from '@/components/auth-context'
import { AIDisclaimer } from '@/components/AIDisclaimer'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetTitle } from '@/components/ui/sheet'
import { getApiErrorMessage } from '@/lib/api'
import { assistantTurn, type Proposal } from '@/lib/assistant-api'
import { clearHistory, loadHistory, saveHistory, type ChatMessage } from '@/lib/assistant-history'
import { OPEN_ASSISTANT } from '@/lib/assistant-open'
import { getMyAIModel } from '@/lib/me-api'
import { ProposalCard } from './ProposalCard'

/**
 * One thing said. Proposals hang off the assistant's turn that produced them and
 * are deliberately not persisted: they are stateless server-side, so a proposal
 * restored from a previous session would be a confirm button for a figure nobody
 * can still see the reasoning for.
 */
type Bubble = { role: 'user' | 'assistant'; content: string; proposals?: Proposal[] }

/** Which book the user is looking at, as the URL says it. */
function portfolioIdFromPath(pathname: string): string {
  const matched = /^\/portfolios\/([^/?]+)/.exec(pathname)
  if (!matched) return ''
  // The create form is not a book, and sending "new" as an id would be a lie.
  return matched[1] === 'new' ? '' : matched[1]
}

const SUGGESTIONS = [
  '昨天买了 1000 块 110022',
  '把 005827 的金额改成 12000',
  '把 600519 加进候选池',
]

export function AssistantDrawer() {
  const [open, setOpen] = useState(false)
  const [bubbles, setBubbles] = useState<Bubble[]>(() => loadHistory())
  const [text, setText] = useState('')
  const [failure, setFailure] = useState('')
  const [lastAsked, setLastAsked] = useState('')
  const { pathname } = useLocation()
  const { user } = useAuth()

  const { data: aiModel, isSuccess: aiLoaded } = useQuery({ queryKey: ['me-ai-model'], queryFn: getMyAIModel })
  // Configured until the query settles, so the warning does not flash at users who
  // are in fact configured.
  const aiConfigured = aiLoaded ? aiModel.ready : true

  useEffect(() => {
    const onOpen = () => setOpen(true)
    window.addEventListener(OPEN_ASSISTANT, onOpen)
    return () => window.removeEventListener(OPEN_ASSISTANT, onOpen)
  }, [])

  // Persisted as an effect rather than inside each append, so there is one place
  // that decides what the stored copy is, and it is always the trimmed one.
  useEffect(() => {
    saveHistory(bubbles.map(({ role, content }) => ({ role, content })))
  }, [bubbles])

  // The history travels as a mutate argument rather than being read from state
  // inside mutationFn: send() appends the user's line in the same tick, and a
  // closure that picked it up would send the message twice — once as the message
  // and once as the last turn of its own history.
  const turn = useMutation({
    mutationFn: (args: { message: string; history: ChatMessage[] }) =>
      assistantTurn({
        message: args.message,
        portfolio_id: portfolioIdFromPath(pathname) || undefined,
        history: args.history,
      }),
    onSuccess: (result) =>
      setBubbles((current) => [
        ...current,
        { role: 'assistant', content: result.reply, proposals: result.proposals },
      ]),
    onError: (err) => setFailure(getApiErrorMessage(err)),
  })

  const send = (message: string) => {
    setFailure('')
    setLastAsked(message)
    const history = bubbles.map(({ role, content }) => ({ role, content }))
    setBubbles((current) => [...current, { role: 'user', content: message }])
    turn.mutate({ message, history })
  }

  const submit = () => {
    const message = text.trim()
    if (!message || turn.isPending || !aiConfigured) return
    setText('')
    send(message)
  }

  const forget = () => {
    setBubbles([])
    clearHistory()
    setFailure('')
  }

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetContent
        side="right"
        // title='' because this drawer renders its own visible SheetTitle: two
        // elements carrying the one id aria-labelledby points at is the bug the
        // primitive's opt-out exists for.
        title=""
        // Wider than the nav rail this primitive was built for: a proposal card has
        // editable fields in it, and 16rem is not enough to read a figure in.
        className="flex w-full flex-col gap-3 sm:w-[26rem] sm:max-w-[90vw]"
      >
        <div className="flex items-center justify-between gap-2 pr-10">
          <SheetTitle className="text-sm font-semibold">AI 助手</SheetTitle>
          <Button type="button" variant="ghost" size="sm" onClick={forget}>清空对话</Button>
        </div>

        {!aiConfigured && (
          <div className="rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-800 dark:border-amber-500/40 dark:bg-amber-950/40 dark:text-amber-200">
            {user?.role === 'admin' ? (
              <>尚未配置 AI，去 <Link to="/accounts" className="underline">账号管理</Link> 配置。</>
            ) : (
              '尚未配置 AI，请联系管理员在账号管理中为你配置。'
            )}
          </div>
        )}

        <div className="flex-1 space-y-3 overflow-y-auto">
          {bubbles.length === 0 && (
            <div className="space-y-2">
              <p className="text-sm text-muted-foreground">说一句就行，比如：</p>
              {SUGGESTIONS.map((suggestion) => (
                <button
                  key={suggestion}
                  type="button"
                  disabled={!aiConfigured}
                  className="block w-full rounded-md border border-border p-2 text-left text-sm hover:bg-accent disabled:opacity-50"
                  onClick={() => send(suggestion)}
                >
                  {suggestion}
                </button>
              ))}
            </div>
          )}

          {bubbles.map((bubble, idx) => (
            <div key={`${bubble.role}-${idx}`} className="space-y-2">
              <p
                className={
                  bubble.role === 'user'
                    ? 'ml-auto w-fit max-w-[85%] rounded-lg bg-primary px-3 py-2 text-sm text-primary-foreground'
                    : 'w-fit max-w-[95%] rounded-lg bg-muted px-3 py-2 text-sm'
                }
              >
                {bubble.content}
              </p>
              {bubble.proposals?.map((proposal, proposalIdx) => (
                <ProposalCard key={`${idx}-${proposalIdx}`} proposal={proposal} />
              ))}
            </div>
          ))}

          {turn.isPending && <p className="text-xs text-muted-foreground">正在想…</p>}

          {failure && (
            <div role="status" className="space-y-2 rounded-md border border-destructive/30 bg-destructive/5 p-2">
              {/* 「没连上」 and 「没听懂」 have to be different sentences. Reporting an
                  upstream outage as a comprehension failure sends the user off to
                  rewrite a message that was fine. */}
              <p className="text-sm text-destructive">AI 没连上：{failure}</p>
              <Button type="button" variant="outline" size="sm" onClick={() => send(lastAsked)} disabled={!lastAsked}>
                重试
              </Button>
            </div>
          )}
        </div>

        <form
          className="flex items-end gap-2"
          onSubmit={(event) => {
            event.preventDefault()
            submit()
          }}
        >
          <Input
            aria-label="跟助手说"
            placeholder="记一笔、改个数、加进观察名单…"
            value={text}
            onChange={(event) => setText(event.target.value)}
          />
          <Button type="submit" size="sm" disabled={!aiConfigured || turn.isPending}>
            <Send className="h-4 w-4" /> 发送
          </Button>
        </form>

        <AIDisclaimer />
      </SheetContent>
    </Sheet>
  )
}
```

- [ ] **Step 5: 挂到全局**

在 `frontend/src/layouts/AppLayout.tsx`：

1. `lucide-react` 的 import 列表里加 `MessageSquare`（保持字母序，插在 `LogOut` 和 `Newspaper` 之间）。
2. 加两个 import：

```tsx
import { AssistantDrawer } from '@/components/assistant/AssistantDrawer'
import { openAssistant } from '@/lib/assistant-open'
```

3. 在 `function SearchTrigger()` 上面加：

```tsx
/** Opens the assistant. Icon-only: the header is already five controls wide. */
function AssistantTrigger() {
  return (
    <button
      type="button"
      aria-label="AI 助手"
      onClick={openAssistant}
      className="inline-flex h-9 w-9 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground"
    >
      <MessageSquare className="h-4 w-4" />
    </button>
  )
}
```

4. header 里 `<SearchTrigger />` 后面加一行 `<AssistantTrigger />`。
5. 文件末尾 `<TaskCenter />` 后面加一行 `<AssistantDrawer />`。

- [ ] **Step 6: 跑测试确认通过**

Run: `node ./node_modules/.bin/vitest run src/components/assistant/ && node ./node_modules/.bin/tsc -b`
Expected: PASS（17 个用例：卡片 10 + 抽屉 7），tsc 无输出

- [ ] **Step 7: 全量回归 + 提交**

Run: `node ./node_modules/.bin/eslint . && node ./node_modules/.bin/vitest run > /tmp/fe-t10.log 2>&1; echo "EXIT=$?"; grep -E "Tests|Test Files" /tmp/fe-t10.log`
Expected: eslint 无输出；`EXIT=0`

`AppLayout` 已有的快照/渲染测试若因多出一个按钮而失败，改测试而不是撤按钮——多一个 header 控件是本 task 的交付内容。

```bash
git add frontend/src/lib/assistant-open.ts frontend/src/components/assistant/AssistantDrawer.tsx frontend/src/components/assistant/AssistantDrawer.test.tsx frontend/src/layouts/AppLayout.tsx
git commit -m "feat(assistant): a global drawer that can act, not just answer

Global because the data entry it is for does not happen on one page: a trade belongs
to a book, a watchlist does not, and a screenshot arrives wherever the user happens to
be standing. The book the URL names travels with every message, which is the best clue
available for 「加进哪本账」 without letting a model guess.

「AI 没连上」 and 「没听懂」 are separate sentences on purpose. Reporting an upstream
outage as a comprehension failure sends the user off to rewrite a message that was
fine, and the retry button resends the original rather than an empty turn.

The conversation is restored from this browser and nothing else, but proposals are
not: they are stateless server-side, so a restored confirm button would be asking
about a figure whose reasoning is no longer on screen."
```

---

### Task 11: 图片那条链路（后端）

设计里最关键的一句：**图片识别本来就跑在任务中心，助手不需要自己的异步机制**。所以带图那一轮做的事是「把图停在既有的 store 里，排既有的那个任务」，然后把 `task_id` 和 `import_id` 交给前端。

第二件事是那个切换：带图而文字沉默时一律当持仓截图（远比交易记录常见），并给一个「这是交易记录」的按钮，按下去带 `intent=add_trade` 重发同一张图，走一个**新的窄视觉抽取器**。猜错只损失一次识别，不会写错数据。

**路由永不看图片字节**：它只被告知有一张图。这让路由保持是一次便宜的纯文本调用。

**Files:**
- Create: `backend/internal/application/assistant_screenshot_queue.go`
- Create: `backend/internal/infrastructure/ai/assistant_vision.go`
- Create: `backend/internal/infrastructure/ai/assistant_vision_test.go`
- Create: `backend/internal/application/assistant_image_test.go`
- Modify: `backend/internal/application/assistant_service.go`
- Modify: `backend/internal/interfaces/http/handlers_assistant.go`
- Modify: `backend/internal/interfaces/http/handlers_portfolio_import.go`（把读图那段提成共用函数）
- Modify: `backend/internal/interfaces/http/router.go`
- Modify: `backend/main.go`
- Test: `backend/internal/interfaces/http/handlers_assistant_image_test.go`

**Interfaces:**
- Consumes: `application.ImportImage`、`application.ValidateImportImage`、`application.ImportStore`、`task.Registry` / `task.Spec` / `task.TypePortfolioImport` / `task.PortfolioImportSpec`、`ai.ImageGenerator`、`ai.NewOpenAIAnalyzer`、`ai.extractJSONPayload`、`domain.TradeProposal`、`domain.ValidateProposal`
- Produces:
  - `application.AssistantScreenshotQueue interface { QueueScreenshot(userID string, image ImportImage) (taskID string, importID string, err error) }`
  - `func application.NewScreenshotQueue(store *ImportStore, tasks *task.Registry) ScreenshotQueue`（实现上者）
  - `application.AssistantVisionPort interface { TradesFromImage(ctx context.Context, req AssistantImageRequest, config domain.AIConfig) ([]domain.TradeProposal, error) }`
  - `application.AssistantImageRequest struct { Image ImportImage; Note string; Today string }`
  - `application.AssistantTurnImageCommand struct { Message string; CurrentPortfolioID string; Intent string; History []AssistantTurnMessage; Image ImportImage }`
  - `func (s *AssistantService) TurnWithImage(ctx context.Context, userID string, cmd AssistantTurnImageCommand) (AssistantTurnResult, error)`
  - `AssistantTurnResult` 追加 `ImportID string \`json:"import_id,omitempty"\``
  - `AssistantServiceArgs` 追加 `Screenshots AssistantScreenshotQueue`、`Vision AssistantVisionPort`
  - `func ai.NewAssistantVision() ai.AssistantVision`、`func ai.NewAssistantVisionWithGenerator(g ImageGenerator) ai.AssistantVision`
  - `httpapi.readUploadedImage(c *gin.Context) (application.ImportImage, bool)`
  - `AssistantUseCase` 追加 `TurnWithImage`

- [ ] **Step 1: 写视觉抽取器的失败测试**

创建 `backend/internal/infrastructure/ai/assistant_vision_test.go`：

```go
package ai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type stubImageGenerator struct {
	out       string
	err       error
	gotSystem string
	gotUser   string
	gotImage  application.ImportImage
}

func (s *stubImageGenerator) GenerateFromImage(
	_ context.Context, systemPrompt, userPrompt string, img application.ImportImage, _ domain.AIConfig,
) (string, error) {
	s.gotSystem, s.gotUser, s.gotImage = systemPrompt, userPrompt, img
	return s.out, s.err
}

func imageRequest() application.AssistantImageRequest {
	return application.AssistantImageRequest{
		Image: application.ImportImage{Filename: "a.png", ContentType: "image/png", Bytes: []byte("x")},
		Note:  "这是今天的成交",
		Today: "2026-08-20",
	}
}

// 一张成交截图上可能好几笔，每笔都要出来，不能只认第一行。
func TestTradesFromImageReadsEveryRow(t *testing.T) {
	gen := &stubImageGenerator{out: `[
      {"code":"110022","name":"易方达消费","side":"buy","trade_date":"2026-08-20","amount":1000,"shares":250.5,"fee":1.5},
      {"code":"005827","side":"sell","trade_date":"2026-08-20","amount":2000}
    ]`}
	trades, err := NewAssistantVisionWithGenerator(gen).TradesFromImage(
		context.Background(), imageRequest(), domain.AIConfig{})
	if err != nil {
		t.Fatalf("TradesFromImage: %v", err)
	}
	if len(trades) != 2 {
		t.Fatalf("got %d trades, want 2", len(trades))
	}
	if trades[0].Code != "110022" || trades[0].Side != domain.TradeSideBuy || trades[0].Amount != 1000 {
		t.Fatalf("first trade = %+v", trades[0])
	}
	if trades[0].Shares == nil || *trades[0].Shares != 250.5 {
		t.Fatalf("shares = %v", trades[0].Shares)
	}
	// 第二笔没写份额：nil 而不是 0，账本把缺份额当未知处理。
	if trades[1].Shares != nil {
		t.Fatalf("shares = %v, want nil for a row that did not state one", trades[1].Shares)
	}
}

// 模型不许自己猜今天几号，否则截图上的「今天」会落到错的日期。
func TestTradesFromImageTellsTheModelTodaysDate(t *testing.T) {
	gen := &stubImageGenerator{out: "[]"}
	if _, err := NewAssistantVisionWithGenerator(gen).TradesFromImage(
		context.Background(), imageRequest(), domain.AIConfig{}); err != nil {
		t.Fatalf("TradesFromImage: %v", err)
	}
	if !strings.Contains(gen.gotUser, "2026-08-20") {
		t.Fatalf("prompt does not carry today: %q", gen.gotUser)
	}
	// 用户随图打的字是最强的线索，也要给模型。
	if !strings.Contains(gen.gotUser, "这是今天的成交") {
		t.Fatalf("prompt does not carry the note: %q", gen.gotUser)
	}
	if !strings.Contains(gen.gotSystem, "只输出 JSON") {
		t.Fatalf("system prompt = %q", gen.gotSystem)
	}
}

// 认不出来就是认不出来：空数组，不许编一笔。
func TestTradesFromImageReturnsNothingRatherThanInventing(t *testing.T) {
	gen := &stubImageGenerator{out: "[]"}
	trades, err := NewAssistantVisionWithGenerator(gen).TradesFromImage(
		context.Background(), imageRequest(), domain.AIConfig{})
	if err != nil || len(trades) != 0 {
		t.Fatalf("trades=%v err=%v", trades, err)
	}
}

// 半个 JSON 不能变成半笔流水：整个丢掉。
func TestTradesFromImageRefusesUnparsableOutput(t *testing.T) {
	gen := &stubImageGenerator{out: `[{"code":"110022",`}
	if _, err := NewAssistantVisionWithGenerator(gen).TradesFromImage(
		context.Background(), imageRequest(), domain.AIConfig{}); err == nil {
		t.Fatal("want an error for output that does not parse")
	}
}

func TestTradesFromImagePassesTheProviderErrorUp(t *testing.T) {
	gen := &stubImageGenerator{err: errors.New("upstream down")}
	if _, err := NewAssistantVisionWithGenerator(gen).TradesFromImage(
		context.Background(), imageRequest(), domain.AIConfig{}); err == nil {
		t.Fatal("want the provider error, not a silent empty result")
	}
}

// 没有图就不该发起一次调用。
func TestTradesFromImageSkipsAnEmptyImage(t *testing.T) {
	gen := &stubImageGenerator{out: "[]"}
	req := imageRequest()
	req.Image.Bytes = nil
	trades, err := NewAssistantVisionWithGenerator(gen).TradesFromImage(
		context.Background(), req, domain.AIConfig{})
	if err != nil || len(trades) != 0 {
		t.Fatalf("trades=%v err=%v", trades, err)
	}
	if gen.gotUser != "" {
		t.Fatal("called the model with no image")
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `$HOME/sdk/go1.24.3/bin/go test -count=1 -run TestTradesFromImage ./internal/infrastructure/ai/`
Expected: FAIL，`undefined: NewAssistantVisionWithGenerator`

- [ ] **Step 3: 写视觉抽取器**

创建 `backend/internal/infrastructure/ai/assistant_vision.go`：

```go
package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

// AssistantVision reads a trade confirmation screenshot.
//
// Separate from VisionImportStructurer rather than a mode of it, for the same
// reason the four text extractors are separate: the accuracy comes from a prompt
// that talks about one thing. A holdings list and a settlement note look nothing
// alike, and one prompt describing both reads worse than either.
type AssistantVision struct {
	generator ImageGenerator
}

func NewAssistantVision() AssistantVision {
	return NewAssistantVisionWithGenerator(NewOpenAIAnalyzer())
}

func NewAssistantVisionWithGenerator(generator ImageGenerator) AssistantVision {
	return AssistantVision{generator: generator}
}

const assistantVisionSystemPrompt = `你是一个严格的信息抽取器。只输出 JSON 数组，不输出 Markdown、解释或代码块。`

// visionTrade is the wire shape. Shares is a pointer so a row that states no
// share count stays unknown instead of becoming zero shares.
type visionTrade struct {
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Side      string   `json:"side"`
	TradeDate string   `json:"trade_date"`
	Amount    float64  `json:"amount"`
	Shares    *float64 `json:"shares"`
	Fee       float64  `json:"fee"`
}

// TradesFromImage reads every settlement row it can see.
func (v AssistantVision) TradesFromImage(
	ctx context.Context, req application.AssistantImageRequest, config domain.AIConfig,
) ([]domain.TradeProposal, error) {
	if len(req.Image.Bytes) == 0 {
		return []domain.TradeProposal{}, nil
	}
	prompt := fmt.Sprintf(`这是一张证券或基金的成交/交割截图，请逐笔提取交易。
每个元素字段为 code, name, side, trade_date, amount, shares, fee。
code 是标的代码；side 只能是 buy、sell、dividend 三者之一。
trade_date 用 YYYY-MM-DD。今天是 %s，截图上写「今天」「本日」时按这个日期算。
amount 是这笔的成交金额（含费用之外的本金），不是持仓市值也不是盈亏。
shares 是份额或股数；截图上没写就整个省略这个字段，不要填 0。
看不全、被截断的行不要输出。一笔都认不出来时输出 []。
用户随图说的是：%s`, req.Today, req.Note)

	report, err := v.generator.GenerateFromImage(ctx, assistantVisionSystemPrompt, prompt, req.Image, config)
	if err != nil {
		return nil, err
	}
	var rows []visionTrade
	if err := json.Unmarshal([]byte(extractJSONPayload(report)), &rows); err != nil {
		// Half a JSON array must not become half a trade: the whole answer goes.
		return nil, fmt.Errorf("parse assistant vision trades JSON: %w", err)
	}
	trades := make([]domain.TradeProposal, 0, len(rows))
	for _, row := range rows {
		trades = append(trades, domain.TradeProposal{
			Code:      row.Code,
			Name:      row.Name,
			Side:      domain.TradeSide(row.Side),
			TradeDate: row.TradeDate,
			Amount:    row.Amount,
			Shares:    row.Shares,
			Fee:       row.Fee,
		})
	}
	return trades, nil
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `gofmt -w . && $HOME/sdk/go1.24.3/bin/go test -count=1 -run TestTradesFromImage ./internal/infrastructure/ai/`
Expected: PASS（6 个用例）

- [ ] **Step 5: 写带图那一轮的失败测试**

创建 `backend/internal/application/assistant_image_test.go`：

```go
package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type stubQueue struct {
	taskID   string
	importID string
	err      error
	calls    int
	gotImage ImportImage
}

func (s *stubQueue) QueueScreenshot(_ string, image ImportImage) (string, string, error) {
	s.calls++
	s.gotImage = image
	return s.taskID, s.importID, s.err
}

type stubVision struct {
	trades []domain.TradeProposal
	err    error
	calls  int
	gotReq AssistantImageRequest
}

func (s *stubVision) TradesFromImage(
	_ context.Context, req AssistantImageRequest, _ domain.AIConfig,
) ([]domain.TradeProposal, error) {
	s.calls++
	s.gotReq = req
	return s.trades, s.err
}

func screenshot() ImportImage {
	return ImportImage{Filename: "a.png", ContentType: "image/png", Bytes: []byte("x")}
}

// 带图而文字沉默：一律当持仓截图（远比交易记录常见），并且说清楚这是个假设。
func TestTurnWithImageDefaultsToAHoldingsScreenshot(t *testing.T) {
	queue := &stubQueue{taskID: "t1", importID: "i1"}
	router := &stubRouter{}
	svc := imageService(t, router, queue, &stubVision{})

	result, err := svc.TurnWithImage(context.Background(), "u1", AssistantTurnImageCommand{Image: screenshot()})
	if err != nil {
		t.Fatalf("TurnWithImage: %v", err)
	}
	if result.TaskID != "t1" || result.ImportID != "i1" {
		t.Fatalf("task=%q import=%q", result.TaskID, result.ImportID)
	}
	// 识别在任务中心跑，助手不新建异步机制，所以这一轮不带提案。
	if len(result.Proposals) != 0 {
		t.Fatalf("proposals = %+v, want none until recognition finishes", result.Proposals)
	}
	if !strings.Contains(result.Reply, "持仓截图") {
		t.Fatalf("reply does not state the assumption: %q", result.Reply)
	}
	// 文字沉默时连路由都不必调：省一次调用，也没有可路由的东西。
	if router.calls != 0 {
		t.Fatalf("routed %d times for a message with no text", router.calls)
	}
}

// 「这是交易记录」那个切换：客户端指定意图，不再问路由。
func TestTurnWithImageHonoursTheExplicitTradeSwitch(t *testing.T) {
	vision := &stubVision{trades: []domain.TradeProposal{
		{Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-20", Amount: 1000},
		{Code: "005827", Side: domain.TradeSideSell, TradeDate: "2026-08-20", Amount: 2000},
	}}
	router := &stubRouter{}
	queue := &stubQueue{taskID: "t1", importID: "i1"}
	svc := imageService(t, router, queue, vision)

	result, err := svc.TurnWithImage(context.Background(), "u1", AssistantTurnImageCommand{
		Image: screenshot(), Intent: string(IntentAddTrade), CurrentPortfolioID: "p1",
	})
	if err != nil {
		t.Fatalf("TurnWithImage: %v", err)
	}
	if router.calls != 0 || queue.calls != 0 {
		t.Fatalf("router=%d queue=%d, want neither for an explicit switch", router.calls, queue.calls)
	}
	if len(result.Proposals) != 2 {
		t.Fatalf("got %d proposals, want one per row", len(result.Proposals))
	}
	for _, proposal := range result.Proposals {
		if proposal.Kind != domain.ProposalAddTrade || proposal.PortfolioID != "p1" {
			t.Fatalf("proposal = %+v", proposal)
		}
		if !strings.Contains(proposal.Summary, "记一笔流水") {
			t.Fatalf("summary = %q", proposal.Summary)
		}
	}
	// 模型不许自己猜今天几号。
	if svcTodayMissing(vision.gotReq.Today) {
		t.Fatalf("today = %q", vision.gotReq.Today)
	}
}

// 提案照样过 domain 校验：一笔金额为 0 的要带上 domain 自己那句话。
func TestTurnWithImageValidatesWhatItRead(t *testing.T) {
	vision := &stubVision{trades: []domain.TradeProposal{
		{Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-20", Amount: 0},
	}}
	svc := imageService(t, &stubRouter{}, &stubQueue{}, vision)

	result, _ := svc.TurnWithImage(context.Background(), "u1", AssistantTurnImageCommand{
		Image: screenshot(), Intent: string(IntentAddTrade), CurrentPortfolioID: "p1",
	})
	if len(result.Proposals) != 1 || len(result.Proposals[0].Problems) == 0 {
		t.Fatalf("proposal = %+v", result.Proposals)
	}
}

// 有文字时路由说话，说的是别的意图就别动那张图——但要说一声图没用上。
func TestTurnWithImageSaysWhenThePictureWasNotUsed(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentWatchlistAdd, PortfolioID: "p1"}}
	extractors := &stubExtractors{watchlist: domain.WatchlistProposal{
		Name: "候选池", Items: []domain.WatchlistItem{{Code: "600519"}},
	}}
	queue := &stubQueue{}
	vision := &stubVision{}
	svc := imageService(t, router, queue, vision)
	svc.extractors = extractors

	result, err := svc.TurnWithImage(context.Background(), "u1", AssistantTurnImageCommand{
		Message: "把 600519 加进候选池", Image: screenshot(),
	})
	if err != nil {
		t.Fatalf("TurnWithImage: %v", err)
	}
	if queue.calls != 0 || vision.calls != 0 {
		t.Fatalf("queue=%d vision=%d", queue.calls, vision.calls)
	}
	if len(result.Proposals) != 1 || result.Proposals[0].Kind != domain.ProposalWatchlistAdd {
		t.Fatalf("proposals = %+v", result.Proposals)
	}
	if !strings.Contains(result.Reply, "这张图") {
		t.Fatalf("reply does not mention the unused picture: %q", result.Reply)
	}
}

// 排不进队列就是没排上：不能回一个假的 task_id 让前端等一个不存在的任务。
func TestTurnWithImageReportsAFailedEnqueue(t *testing.T) {
	svc := imageService(t, &stubRouter{}, &stubQueue{err: errors.New("queue full")}, &stubVision{})
	if _, err := svc.TurnWithImage(context.Background(), "u1", AssistantTurnImageCommand{Image: screenshot()}); err == nil {
		t.Fatal("want an error when the recognition could not be queued")
	}
}

// 视觉调用失败要说「这张图读不出成交」，不能说成「没听懂你说什么」。
func TestTurnWithImageSaysTheRecognitionFailedNotThatItMisunderstood(t *testing.T) {
	svc := imageService(t, &stubRouter{}, &stubQueue{}, &stubVision{err: errors.New("upstream down")})

	result, err := svc.TurnWithImage(context.Background(), "u1", AssistantTurnImageCommand{
		Image: screenshot(), Intent: string(IntentAddTrade), CurrentPortfolioID: "p1",
	})
	if err != nil {
		t.Fatalf("a failed recognition is a normal answer, got err=%v", err)
	}
	if len(result.Proposals) != 0 {
		t.Fatalf("proposals = %+v", result.Proposals)
	}
	if !strings.Contains(result.Reply, "读不出") {
		t.Fatalf("reply = %q", result.Reply)
	}
}
```

在同文件顶部补两个小辅助（`fakeIndexSource` 与 `fakeConfigSource` 在 Task 2 / Task 5 的测试文件里已有，直接复用）：

```go
func imageService(t *testing.T, router *stubRouter, queue *stubQueue, vision *stubVision) *AssistantService {
	t.Helper()
	svc := turnService(t, router, &stubExtractors{})
	svc.screenshots = queue
	svc.vision = vision
	return svc
}

// svcTodayMissing keeps the date assertion in one place: a blank date means the
// model was left to guess what day it is.
func svcTodayMissing(today string) bool { return strings.TrimSpace(today) == "" }
```

若 Task 5 的测试文件里那个构造 helper 不叫 `turnService`，用 `grep -n "func .*Service(t \*testing.T" internal/application/assistant_turn_test.go` 找到真名再用；**不要新写一个构造函数**，两个文件在同一个包里，重名会编译不过。

- [ ] **Step 6: 跑测试确认失败**

Run: `$HOME/sdk/go1.24.3/bin/go test -count=1 -run TestTurnWithImage ./internal/application/`
Expected: FAIL，`svc.screenshots undefined` / `undefined: AssistantTurnImageCommand`

- [ ] **Step 7: 写队列适配器**

创建 `backend/internal/application/assistant_screenshot_queue.go`：

```go
package application

import "market-backend/internal/application/task"

// AssistantScreenshotQueue parks a picture and queues the recognition that
// already exists.
//
// An interface so the service can be tested without a task registry, and so it
// is visible in one line that the assistant's only relationship with image
// recognition is 「排既有的那个任务」.
type AssistantScreenshotQueue interface {
	QueueScreenshot(userID string, image ImportImage) (taskID string, importID string, err error)
}

// ScreenshotQueue is the real one: the same store the import form's uploads land
// in, and the same task type the import form enqueues.
//
// This is the first import of application/task from application itself. It is
// one-directional — task imports only domain — so there is no cycle.
type ScreenshotQueue struct {
	store *ImportStore
	tasks *task.Registry
}

func NewScreenshotQueue(store *ImportStore, tasks *task.Registry) ScreenshotQueue {
	return ScreenshotQueue{store: store, tasks: tasks}
}

func (q ScreenshotQueue) QueueScreenshot(userID string, image ImportImage) (string, string, error) {
	if q.store == nil || q.tasks == nil {
		return "", "", errImportUnavailable
	}
	importID := q.store.Put(userID, image)
	taskID, err := q.tasks.EnqueueChecked(task.Spec{
		Type:   task.TypePortfolioImport,
		Label:  "截图导入（助手）",
		UserID: userID,
		Import: &task.PortfolioImportSpec{ImportID: importID},
	})
	if err != nil {
		// Nothing will ever read this screenshot, so do not hold 8MB of it until
		// the entry expires.
		q.store.Drop(importID)
		return "", "", err
	}
	return taskID, importID, nil
}
```

`errImportUnavailable` 加在同文件：

```go
// errImportUnavailable is what a build without image import says, in the same
// words the import endpoint uses.
var errImportUnavailable = errors.New("截图导入未启用")
```

（记得 import `"errors"`。若 `internal/application` 里已有同义哨兵，用它，不要再造一个——`grep -rn "截图导入未启用" internal/` 先看一眼。）

- [ ] **Step 8: 写带图那一轮**

在 `backend/internal/application/assistant_service.go`：

1. `AssistantServiceArgs` 加两行、`AssistantService` 加两个字段、`NewAssistantService` 里各接一行：

```go
	Screenshots AssistantScreenshotQueue
	Vision      AssistantVisionPort
```
```go
	screenshots AssistantScreenshotQueue
	vision      AssistantVisionPort
```
```go
		screenshots: args.Screenshots,
		vision:      args.Vision,
```

2. `AssistantTurnResult` 加一行：

```go
	// ImportID is the recognition the drawer collects once TaskID succeeds.
	ImportID string `json:"import_id,omitempty"`
```

3. 在 `Turn` 后面加：

```go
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

	// No text and no override: take it as a holdings screenshot.
	if message == "" {
		return s.queueScreenshot(userID, cmd.Image)
	}

	aiConfig, err := s.config.GetAIConfig(ctx)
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
		History:            cmd.History,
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
	aiConfig, err := s.config.GetAIConfig(ctx)
	if err != nil {
		return AssistantTurnResult{}, err
	}
	trades, err := s.vision.TradesFromImage(ctx, AssistantImageRequest{
		Image: cmd.Image,
		Note:  message,
		Today: s.now().In(marketZone()).Format("2006-01-02"),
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

	book := s.book(ctx, userID, cmd.CurrentPortfolioID)
	proposals := make([]domain.Proposal, 0, len(trades))
	for i := range trades {
		trade := trades[i]
		proposal := domain.Proposal{
			Kind:        domain.ProposalAddTrade,
			PortfolioID: cmd.CurrentPortfolioID,
			Trade:       &trade,
		}
		proposal.Summary = "我理解成：" + proposal.Kind.Label()
		proposal.Problems = domain.ValidateProposal(proposal, book, s.now())
		proposals = append(proposals, proposal)
	}
	return AssistantTurnResult{
		Reply:     fmt.Sprintf("从这张图上读到 %d 笔，逐笔确认一下。", len(proposals)),
		Proposals: proposals,
	}, nil
}
```

`AssistantRouteRequest` 加一个字段（Task 3 的文件），并在路由 prompt 里带上这句话：

```go
	// HasImage tells the router a picture came along. It never sees the bytes —
	// that would turn a cheap text call into a multimodal one for every turn.
	HasImage bool
```

在 `assistant_router.go` 拼 user prompt 的地方，`HasImage` 为真时追加一行：`本轮附带了一张图片（你看不到内容）。`，并在意图说明里写明：图片通常是持仓截图，除非文字明确说是成交/交割记录。

- [ ] **Step 9: 跑测试确认通过**

Run: `gofmt -w . && $HOME/sdk/go1.24.3/bin/go test -count=1 -run 'TestTurnWithImage|TestTurn' ./internal/application/`
Expected: PASS（带图 6 个 + Task 5 的纯文本用例全部仍绿）

- [ ] **Step 10: 端点收 multipart**

先把读图那段从 `handlers_portfolio_import.go` 提出来（两个端点要同一套 8MB 上限和同一套错误措辞）。在该文件里加：

```go
// maxUploadedImageBytes is the ceiling for one screenshot. It matches the route's
// requestSizeLimit, so an oversized file is refused with a sentence rather than a
// truncated read.
const maxUploadedImageBytes = 8 << 20

// readUploadedImage pulls the "image" part out of a multipart request and answers
// with it, or writes the error and returns false.
//
// Shared by the import endpoint and the assistant's turn: the same limit, the same
// format check and the same wording, because to the user it is the same act.
func readUploadedImage(c *gin.Context) (application.ImportImage, bool) {
	file, err := c.FormFile("image")
	if err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "请先选择要识别的截图")
		return application.ImportImage{}, false
	}
	contentType := file.Header.Get("Content-Type")
	if contentType == "" || contentType == "application/octet-stream" {
		contentType = detectImageContentTypeFromFilename(file.Filename)
	}
	opened, err := file.Open()
	if err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return application.ImportImage{}, false
	}
	defer opened.Close()

	bytes, err := io.ReadAll(io.LimitReader(opened, maxUploadedImageBytes+1))
	if err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return application.ImportImage{}, false
	}
	if len(bytes) > maxUploadedImageBytes {
		writeError(c, http.StatusRequestEntityTooLarge, "VALIDATION_ERROR", "截图超过 8MB 上限，请压缩后重试")
		return application.ImportImage{}, false
	}

	image := application.ImportImage{Filename: file.Filename, ContentType: contentType, Bytes: bytes}
	// Checked here rather than left to the worker: a wrong format is the user's to
	// fix, and a failed task is a slower, vaguer way of telling them so.
	if err := application.ValidateImportImage(image); err != nil {
		writePortfolioImportError(c, err)
		return application.ImportImage{}, false
	}
	return image, true
}
```

然后把 `UploadScreenshot` 里从 `file, err := c.FormFile("image")` 到 `ValidateImportImage` 那一整段（原第 45–87 行）换成：

```go
	image, ok := readUploadedImage(c)
	if !ok {
		return
	}
```

`total_amount` 那段留在 `UploadScreenshot`（只有它需要）。跑一遍既有测试确认没改坏：

Run: `$HOME/sdk/go1.24.3/bin/go test -count=1 -run TestUploadScreenshot ./internal/interfaces/http/`
Expected: PASS

- [ ] **Step 11: 写端点测试**

创建 `backend/internal/interfaces/http/handlers_assistant_image_test.go`：

```go
package httpapi

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
)

func (f *fakeAssistantUC) TurnWithImage(
	_ context.Context, _ string, cmd application.AssistantTurnImageCommand,
) (application.AssistantTurnResult, error) {
	f.gotImageTurn = cmd
	return f.turnResult, f.turnErr
}

func multipartTurn(t *testing.T, fields map[string]string, filename string, content []byte) (*http.Request, error) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			return nil, err
		}
	}
	part, err := writer.CreateFormFile("image", filename)
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(content); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	req := httptest.NewRequest(http.MethodPost, "/api/assistant/turn", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req, nil
}

// pngBytes is a real 1x1 PNG: ValidateImportImage sniffs the content, so a file
// named .png full of "x" is not enough.
var pngBytes = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
	0x42, 0x60, 0x82,
}

func TestAssistantTurnAcceptsAnImage(t *testing.T) {
	uc := &fakeAssistantUC{turnResult: application.AssistantTurnResult{
		Reply: "正在识别", TaskID: "t1", ImportID: "i1",
	}}
	req, err := multipartTurn(t, map[string]string{
		"message":      "这是我的持仓",
		"portfolio_id": "p1",
		"intent":       "add_trade",
		"history":      `[{"role":"user","content":"你好"}]`,
	}, "holdings.png", pngBytes)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	rec := httptest.NewRecorder()
	assistantRouter(uc).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	got := uc.gotImageTurn
	if len(got.Image.Bytes) == 0 || got.Message != "这是我的持仓" || got.CurrentPortfolioID != "p1" {
		t.Fatalf("cmd = %+v", got)
	}
	// 那个切换靠这个字段传下去。
	if got.Intent != "add_trade" {
		t.Fatalf("intent = %q", got.Intent)
	}
	if len(got.History) != 1 || got.History[0].Content != "你好" {
		t.Fatalf("history = %+v", got.History)
	}
}

// 不是图片就别排任务：让用户当场知道，而不是等一个注定失败的任务。
func TestAssistantTurnRefusesSomethingThatIsNotAnImage(t *testing.T) {
	uc := &fakeAssistantUC{}
	req, err := multipartTurn(t, nil, "notes.txt", []byte("这不是图片"))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	rec := httptest.NewRecorder()
	assistantRouter(uc).ServeHTTP(rec, req)

	if rec.Code < 400 || rec.Code >= 500 {
		t.Fatalf("status=%d, want a 4xx", rec.Code)
	}
}

// 坏掉的 history 不该把整轮变成 500。
func TestAssistantTurnRejectsUnreadableHistory(t *testing.T) {
	uc := &fakeAssistantUC{}
	req, err := multipartTurn(t, map[string]string{"history": "not json"}, "a.png", pngBytes)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	rec := httptest.NewRecorder()
	assistantRouter(uc).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}
```

并在 `handlers_assistant_test.go` 的 `fakeAssistantUC` 上加一个字段：`gotImageTurn application.AssistantTurnImageCommand`。

- [ ] **Step 12: 改 handler 与路由**

`backend/internal/interfaces/http/handlers_assistant.go`：

1. `AssistantUseCase` 加一行：

```go
	TurnWithImage(ctx context.Context, userID string, cmd application.AssistantTurnImageCommand) (application.AssistantTurnResult, error)
```

2. `Turn` 开头（在 nil 检查之后）加分支：

```go
	// A picture arrives as multipart; everything else is JSON. One route rather than
	// two, because to the drawer it is the same act — send what I have.
	if strings.HasPrefix(c.ContentType(), "multipart/form-data") {
		h.turnWithImage(c)
		return
	}
```

3. 加新方法：

```go
// turnWithImage is the same turn with a picture attached.
func (h AssistantHandler) turnWithImage(c *gin.Context) {
	image, ok := readUploadedImage(c)
	if !ok {
		return
	}
	var history []application.AssistantTurnMessage
	if raw := strings.TrimSpace(c.PostForm("history")); raw != "" {
		if err := json.Unmarshal([]byte(raw), &history); err != nil {
			writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", "对话历史格式不正确")
			return
		}
	}
	result, err := h.assistant.TurnWithImage(c.Request.Context(), currentUserID(c), application.AssistantTurnImageCommand{
		Message:            c.PostForm("message"),
		CurrentPortfolioID: c.PostForm("portfolio_id"),
		Intent:             c.PostForm("intent"),
		History:            history,
		Image:              image,
	})
	if err != nil {
		writeAssistantError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
```

把 `"encoding/json"` 和 `"strings"` 加进 import。

`router.go` 里那条路由改成（去掉 `requireJSONContentType()`，因为它会挡掉 multipart；改成体积上限）：

```go
		api.POST("/assistant/turn", simpleRateLimit(assistantTurnsPerMinute, time.Minute),
			requestSizeLimit(8<<20), args.AssistantHandler.Turn)
```

`/assistant/apply` 保留 `requireJSONContentType()`。

- [ ] **Step 13: 装配**

`backend/main.go` 里 `assistantService` 那段加两行（`importStore`、`taskRegistry` 已在作用域内；若名字不同用 `grep -n "NewPortfolioImportHandler" main.go` 找到实参真名）：

```go
		Screenshots: application.NewScreenshotQueue(importStore, taskRegistry),
		Vision:      ai.NewAssistantVision(),
```

- [ ] **Step 14: 跑测试确认通过**

Run: `gofmt -w . && $HOME/sdk/go1.24.3/bin/go build ./... && $HOME/sdk/go1.24.3/bin/go test -count=1 -run 'TestAssistant|TestUploadScreenshot' ./internal/interfaces/http/`
Expected: PASS（助手 11 个 + 既有上传用例全绿）

- [ ] **Step 15: 全包回归 + 提交**

Run: `test -z "$(gofmt -l .)" && $HOME/sdk/go1.24.3/bin/go vet ./... && $HOME/sdk/go1.24.3/bin/go test -count=1 -p 2 ./... 2>&1 | grep -E "^(FAIL|---)"`
Expected: 无输出

```bash
git add backend/internal/application/assistant_screenshot_queue.go backend/internal/application/assistant_service.go backend/internal/application/assistant_image_test.go backend/internal/application/assistant_route.go backend/internal/infrastructure/ai/assistant_vision.go backend/internal/infrastructure/ai/assistant_vision_test.go backend/internal/infrastructure/ai/assistant_router.go backend/internal/interfaces/http/handlers_assistant.go backend/internal/interfaces/http/handlers_assistant_test.go backend/internal/interfaces/http/handlers_assistant_image_test.go backend/internal/interfaces/http/handlers_portfolio_import.go backend/internal/interfaces/http/router.go backend/main.go
git commit -m "feat(assistant): send it a screenshot, and it queues the recognition that exists

Reading a long holdings screenshot is a minutes-long job that already runs in the task
centre, so the assistant does not get an async mechanism of its own: it parks the
picture where the import form parks it, queues the same task, and hands back the task
and import ids. A failed enqueue is reported as one — a fake task id would leave the
drawer waiting on something that does not exist.

The router never sees the bytes. It is told a picture came along and decides on the
text, which keeps it one cheap text call instead of a multimodal one on every turn.
With no text there is nothing to route, so the picture is taken as a holdings
screenshot — far more common than a settlement note — the reply says that out loud, and
the client offers the other reading. A wrong guess costs one recognition; it cannot
write anything.

A settlement screenshot gets its own narrow extractor rather than a mode of the
holdings one, for the reason the four text extractors are separate: the accuracy comes
from a prompt that talks about one thing. A row that states no share count stays
unknown rather than becoming zero shares, and half a JSON array is discarded whole
instead of becoming half a trade.

「这张图读不出成交」 and 「没听懂你说什么」 are answered as different failures, so a
recognition that failed does not send the user off to rephrase a message that was fine."
```

---

### Task 12: 图片那条链路（前端）与导入深链的落点

抽屉里能发图，识别完出一张带深链的卡片，链接点开落在既有的导入预览上。**导入卡片是前端拼的**：后端那一轮结束时识别还没跑完，`recognized` 的数只有预览里才有。

**Files:**
- Modify: `frontend/src/lib/assistant-api.ts`
- Modify: `frontend/src/components/assistant/AssistantDrawer.tsx`
- Modify: `frontend/src/components/assistant/AssistantDrawer.test.tsx`（补一个 task-center mock）
- Modify: `frontend/src/components/PortfolioScreenshotImport.tsx`
- Modify: `frontend/src/pages/PortfolioFormPage.tsx`
- Test: `frontend/src/components/assistant/AssistantDrawerImage.test.tsx`
- Test: `frontend/src/components/PortfolioScreenshotImport.test.tsx`（追加认领用例）

**Interfaces:**
- Consumes: `useTaskCenter` from `@/components/task-center-context`；`getPortfolioImportPreview` from `@/lib/portfolio-import-api`；`useSearchParams` from `react-router-dom`
- Produces:
  - `async function assistantTurnWithImage(body: { message: string; portfolio_id?: string; intent?: string; history: ChatMessage[]; image: File }): Promise<AssistantTurnResult>`
  - `AssistantTurnResult` 追加 `import_id?: string`
  - `PortfolioScreenshotImport` 追加可选 prop `adoptImportId?: string`

- [ ] **Step 1: 写失败的测试（抽屉）**

创建 `frontend/src/components/assistant/AssistantDrawerImage.test.tsx`：

```tsx
import { afterEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { Task } from '@/types'

vi.mock('@/lib/assistant-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/assistant-api')>('@/lib/assistant-api')
  return { ...actual, assistantTurn: vi.fn(), assistantTurnWithImage: vi.fn(), assistantApply: vi.fn() }
})
vi.mock('@/lib/me-api', () => ({ getMyAIModel: vi.fn() }))
vi.mock('@/lib/portfolio-api', () => ({ listPortfolios: vi.fn(), getPortfolio: vi.fn() }))
vi.mock('@/lib/portfolio-import-api', () => ({ getPortfolioImportPreview: vi.fn() }))
vi.mock('@/components/auth-context', () => ({ useAuth: () => ({ user: { role: 'admin' }, status: 'authenticated' }) }))

// 识别跑在任务中心：这个 map 就是那台服务器。
const tasks = new Map<string, Task>()
vi.mock('@/components/task-center-context', () => ({
  useTaskCenter: () => ({ getTask: (id?: string | null) => (id ? tasks.get(id) : undefined) }),
}))

import { AssistantDrawer } from './AssistantDrawer'
import { openAssistant } from '@/lib/assistant-open'
import { assistantTurnWithImage } from '@/lib/assistant-api'
import { getMyAIModel } from '@/lib/me-api'
import { getPortfolioImportPreview } from '@/lib/portfolio-import-api'

const mockedUpload = vi.mocked(assistantTurnWithImage)
const mockedModel = vi.mocked(getMyAIModel)
const mockedPreview = vi.mocked(getPortfolioImportPreview)

const recognizing = (id = 'task-1'): Task => ({
  id, type: 'portfolio_import', label: '截图导入（助手）', status: 'running',
  stage: 'recognize', stage_message: '正在识别截图 3/11 段', created_at: 1, can_retry: false,
})
const finished = (id = 'task-1'): Task => ({
  id, type: 'portfolio_import', label: '截图导入（助手）', status: 'succeeded',
  created_at: 1, can_retry: false,
})

// candidates 和 warnings 是必填的：省掉它们 tsc -b 会拦下来。
function previewItem(name: string, amount: number) {
  return { name, amount, candidates: [], warnings: [] }
}

function png() {
  return new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], 'holdings.png', { type: 'image/png' })
}

function renderDrawer(path = '/dashboard') {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <AssistantDrawer />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

async function openDrawer() {
  await act(async () => {
    openAssistant()
  })
}

describe('AssistantDrawer with a picture', () => {
  afterEach(() => {
    cleanup()
    localStorage.clear()
    tasks.clear()
    mockedUpload.mockReset()
    mockedModel.mockReset()
    mockedPreview.mockReset()
  })

  // 识别还在跑的时候不能已经有卡片：那张卡上的数只有预览里才有。
  it('offers nothing while the recognition is still running', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedUpload.mockResolvedValueOnce({
      reply: '我理解成：持仓截图，正在识别，识别完把结果给你。',
      proposals: [],
      task_id: 'task-1',
      import_id: 'import-1',
    })
    tasks.set('task-1', recognizing())
    renderDrawer()
    await openDrawer()

    await userEvent.upload(await screen.findByLabelText('上传截图'), png())

    await waitFor(() => expect(mockedUpload).toHaveBeenCalledTimes(1))
    // 进度用任务自己那句话，和导入表单里显示的是同一句。
    expect(await screen.findByText(/正在识别截图 3\/11 段/)).toBeTruthy()
    expect(screen.queryByRole('link', { name: '去导入预览确认' })).toBeNull()
    expect(mockedPreview).not.toHaveBeenCalled()
  })

  // 卡片上的数和分段报告都来自预览：后端那一轮答完时识别还没跑。
  it('builds the card from the preview once recognition has finished', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedUpload.mockResolvedValueOnce({
      reply: '我理解成：持仓截图，正在识别，识别完把结果给你。',
      proposals: [],
      task_id: 'task-1',
      import_id: 'import-1',
    })
    mockedPreview.mockResolvedValueOnce({
      id: 'import-1',
      items: [previewItem('易方达消费', 1000), previewItem('鹏华新能源', 2000)],
      warnings: ['第 3 段没认出来'],
      engine: 'vision',
      ocr_provider: '',
    })
    tasks.set('task-1', finished())
    renderDrawer()
    await openDrawer()

    await userEvent.upload(await screen.findByLabelText('上传截图'), png())

    expect(await screen.findByText('认出 2 个持仓')).toBeTruthy()
    expect(screen.getByText('第 3 段没认出来')).toBeTruthy()
    expect(screen.getByRole('link', { name: '去导入预览确认' })).toHaveAttribute(
      'href',
      '/portfolios/new?import=import-1',
    )
    // 只捞一次预览：重捞会把用户在预览页填过的东西盖掉。
    expect(mockedPreview).toHaveBeenCalledTimes(1)
  })

  // 在某本账上传，深链就落到那本账的编辑页。
  it('lands the deep link on the book the user was looking at', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedUpload.mockResolvedValueOnce({ reply: '正在识别', proposals: [], task_id: 'task-1', import_id: 'import-1' })
    mockedPreview.mockResolvedValueOnce({
      id: 'import-1', items: [previewItem('易方达消费', 1000)], warnings: [], engine: 'vision', ocr_provider: '',
    })
    tasks.set('task-1', finished())
    renderDrawer('/portfolios/p1')
    await openDrawer()

    await userEvent.upload(await screen.findByLabelText('上传截图'), png())

    expect(await screen.findByRole('link', { name: '去导入预览确认' })).toHaveAttribute(
      'href',
      '/portfolios/p1/edit?import=import-1',
    )
  })

  // 那个切换：同一张图按成交记录再读一次。
  it('can re-read the same picture as a trade record', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedUpload.mockResolvedValueOnce({ reply: '正在识别', proposals: [], task_id: 'task-1', import_id: 'import-1' })
    tasks.set('task-1', recognizing())
    renderDrawer('/portfolios/p1')
    await openDrawer()

    await userEvent.upload(await screen.findByLabelText('上传截图'), png())
    await waitFor(() => expect(mockedUpload).toHaveBeenCalledTimes(1))
    expect(mockedUpload.mock.calls[0][0].intent).toBeUndefined()

    mockedUpload.mockResolvedValueOnce({
      reply: '从这张图上读到 1 笔，逐笔确认一下。',
      proposals: [{
        kind: 'add_trade', summary: '我理解成：记一笔流水', portfolio_id: 'p1',
        trade: { code: '110022', side: 'buy', trade_date: '2026-08-20', amount: 1000 },
      }],
    })
    await userEvent.click(await screen.findByRole('button', { name: '这是交易记录' }))

    await waitFor(() => expect(mockedUpload).toHaveBeenCalledTimes(2))
    expect(mockedUpload.mock.calls[1][0].intent).toBe('add_trade')
    expect(await screen.findByText('我理解成：记一笔流水')).toBeTruthy()
    // 换了读法，原来那个识别就不等了。
    expect(screen.queryByText(/正在识别截图/)).toBeNull()
  })

  // 识别失败要说识别失败，不能停在「正在识别」上。
  it('says the recognition failed instead of waiting forever', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedUpload.mockResolvedValueOnce({ reply: '正在识别', proposals: [], task_id: 'task-1', import_id: 'import-1' })
    tasks.set('task-1', {
      id: 'task-1', type: 'portfolio_import', label: '截图导入（助手）', status: 'failed',
      error: '视觉识别失败，OCR 回退也失败', created_at: 1, can_retry: true,
    })
    renderDrawer()
    await openDrawer()

    await userEvent.upload(await screen.findByLabelText('上传截图'), png())

    expect(await screen.findByText(/视觉识别失败，OCR 回退也失败/)).toBeTruthy()
    expect(mockedPreview).not.toHaveBeenCalled()
  })
})
```

- [ ] **Step 2: 跑测试确认失败**

Run: `export PATH=$HOME/.nvm/versions/node/v20.20.0/bin:$PATH && node ./node_modules/.bin/vitest run src/components/assistant/AssistantDrawerImage.test.tsx`
Expected: FAIL，`assistantTurnWithImage is not a function` 或找不到 `上传截图`

- [ ] **Step 3: 加 multipart 客户端**

在 `frontend/src/lib/assistant-api.ts`：

1. `AssistantTurnResult` 加一行：

```ts
  /** Where the recognition's preview will be readable once task_id succeeds. */
  import_id?: string
```

2. 文件末尾加：

```ts
/**
 * The same turn, with a picture.
 *
 * multipart rather than a base64 field: an 8MB screenshot inflates by a third in
 * base64, and the server already has one multipart image reader with the size limit
 * and the format check in it.
 */
export async function assistantTurnWithImage(body: {
  message: string
  portfolio_id?: string
  /** Set to 'add_trade' when the user presses 「这是交易记录」. */
  intent?: string
  history: ChatMessage[]
  image: File
}): Promise<AssistantTurnResult> {
  const form = new FormData()
  form.append('image', body.image)
  form.append('message', body.message)
  if (body.portfolio_id) form.append('portfolio_id', body.portfolio_id)
  if (body.intent) form.append('intent', body.intent)
  form.append('history', JSON.stringify(body.history))
  // No Content-Type header on purpose: the browser has to set the boundary.
  return (await client.post<AssistantTurnResult>('/assistant/turn', form)).data
}
```

- [ ] **Step 4: 抽屉接上图片**

在 `frontend/src/components/assistant/AssistantDrawer.tsx`：

1. import 补齐：

```tsx
import { useEffect, useRef, useState } from 'react'
import { ImagePlus, Send } from 'lucide-react'
import { useTaskCenter } from '@/components/task-center-context'
import { assistantTurn, assistantTurnWithImage, type Proposal } from '@/lib/assistant-api'
import { getPortfolioImportPreview } from '@/lib/portfolio-import-api'
```

2. `Bubble` 下面加一个类型：

```tsx
/** A recognition this drawer is waiting on. Not persisted: it belongs to this tab. */
type PendingImport = { taskId: string; importId: string; portfolioId: string }
```

3. 状态：

```tsx
  const [pending, setPending] = useState<PendingImport | null>(null)
  // Kept so 「这是交易记录」 can re-read the same picture without asking for the file
  // again. Lost on reload, which is why the switch disappears then.
  const [picture, setPicture] = useState<File | null>(null)
  // One collect per import: a second fetch would replace rows the user has since
  // typed codes into.
  const collected = useRef<Set<string>>(new Set())
  const { getTask } = useTaskCenter()
  const importTask = getTask(pending?.taskId)
```

4. 上传的 mutation 与发送函数（放在 `turn` 后面）：

```tsx
  const upload = useMutation({
    mutationFn: (args: { file: File; message: string; history: ChatMessage[]; intent?: string }) =>
      assistantTurnWithImage({
        message: args.message,
        portfolio_id: portfolioIdFromPath(pathname) || undefined,
        intent: args.intent,
        history: args.history,
        image: args.file,
      }),
    onSuccess: (result) => {
      setBubbles((current) => [
        ...current,
        { role: 'assistant', content: result.reply, proposals: result.proposals },
      ])
      // Only a queued recognition gives both ids; a trade reading answers inline.
      if (result.task_id && result.import_id) {
        setPending({
          taskId: result.task_id,
          importId: result.import_id,
          portfolioId: portfolioIdFromPath(pathname),
        })
      } else {
        setPending(null)
      }
    },
    onError: (err) => setFailure(getApiErrorMessage(err)),
  })

  const sendPicture = (file: File, intent?: string) => {
    setFailure('')
    setPicture(file)
    setPending(null)
    const said = text.trim()
    const history = bubbles.map(({ role, content }) => ({ role, content }))
    setBubbles((current) => [
      ...current,
      { role: 'user', content: said === '' ? '（发了一张截图）' : said },
    ])
    setText('')
    upload.mutate({ file, message: said, history, intent })
  }
```

5. 收识别结果的 effect（放在持久化那个 effect 后面）：

```tsx
  // Recognition finishes in the task centre, so this is the drawer noticing rather
  // than the drawer waiting: the same thing that lets a reload pick it back up.
  useEffect(() => {
    if (!pending || !importTask) return
    if (importTask.status === 'failed' || importTask.status === 'canceled') {
      const why = importTask.error || '未记录原因'
      setBubbles((current) => [
        ...current,
        { role: 'assistant', content: `这张截图没识别出来：${why}` },
      ])
      setPending(null)
      return
    }
    if (importTask.status !== 'succeeded' || collected.current.has(pending.importId)) return

    collected.current.add(pending.importId)
    const { importId, portfolioId } = pending
    let alive = true
    getPortfolioImportPreview(importId)
      .then((preview) => {
        if (!alive) return
        setBubbles((current) => [
          ...current,
          {
            role: 'assistant',
            content: '识别完了，去导入预览里确认代码就行。',
            proposals: [{
              kind: 'import_holdings',
              summary: '我理解成：持仓截图',
              portfolio_id: portfolioId || undefined,
              // The count comes from the preview: when the turn answered, recognition
              // had not run yet, so the server could not have known it.
              import: { import_id: importId, recognized: preview.items.length, warnings: preview.warnings },
            }],
          },
        ])
        setPending(null)
      })
      .catch((err: unknown) => {
        if (!alive) return
        setBubbles((current) => [
          ...current,
          { role: 'assistant', content: `识别结果取不回来了：${getApiErrorMessage(err)}` },
        ])
        setPending(null)
      })
    return () => {
      alive = false
    }
  }, [pending, importTask])
```

6. UI：消息流末尾（`turn.isPending` 那行旁边）加进行中的块与切换按钮：

```tsx
          {upload.isPending && <p className="text-xs text-muted-foreground">正在上传截图…</p>}

          {pending && (
            <div role="status" className="space-y-2 rounded-md border border-border p-2">
              <p className="text-xs text-muted-foreground">
                {importTask?.stage_message || '正在识别截图…'}
              </p>
              {/* 带图而文字沉默时只能猜，所以把另一种读法摆在旁边。猜错只损失一次识别。 */}
              {picture && (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => sendPicture(picture, 'add_trade')}
                >
                  这是交易记录
                </Button>
              )}
            </div>
          )}
```

7. `AssistantDrawer.test.tsx`（Task 10 那个文件）顶部补一行 mock——抽屉现在要用任务中心，缺了它那一整个文件会抛 `useTaskCenter must be used within TaskCenterProvider`：

```tsx
vi.mock('@/components/task-center-context', () => ({
  useTaskCenter: () => ({ getTask: () => undefined }),
}))
```

8. 输入行左边加图片按钮：

```tsx
          <label className="inline-flex h-9 shrink-0 cursor-pointer items-center gap-1 rounded-md border border-input px-2 text-sm hover:bg-accent focus-within:ring-2 focus-within:ring-ring">
            <ImagePlus className="h-4 w-4" />
            <input
              aria-label="上传截图"
              type="file"
              accept="image/png,image/jpeg"
              className="sr-only"
              disabled={!aiConfigured || upload.isPending}
              onChange={(event) => {
                const file = event.target.files?.[0]
                // Cleared so picking the same file twice fires again.
                event.target.value = ''
                if (file) sendPicture(file)
              }}
            />
          </label>
```

- [ ] **Step 5: 跑测试确认通过**

Run: `node ./node_modules/.bin/vitest run src/components/assistant/ && node ./node_modules/.bin/tsc -b`
Expected: PASS（卡片 10 + 抽屉 7 + 图片 5 = 22），tsc 无输出

- [ ] **Step 6: 写深链落点的失败测试**

在 `frontend/src/components/PortfolioScreenshotImport.test.tsx` 末尾（`describe` 内）追加：

```tsx
  // 助手给的链接把 import id 带到了这里。这个组件没发起过这次识别，但结果是同一个。
  it('adopts an import handed to it by a link', async () => {
    vi.mocked(getPortfolioImportPreview).mockResolvedValueOnce(screenshotPreview)
    render(<PortfolioScreenshotImport mode="create" adoptImportId="import-1" onApply={vi.fn()} />)

    await waitFor(() => expect(getPortfolioImportPreview).toHaveBeenCalledWith('import-1'))
    expect(await screen.findByDisplayValue('016067')).toBeTruthy()
  })

  // 认领一次就够：重复认领会把用户已经在表单里改过的行盖回去。
  it('adopts it only once', async () => {
    vi.mocked(getPortfolioImportPreview).mockResolvedValue(screenshotPreview)
    const { rerender } = render(
      <PortfolioScreenshotImport mode="create" adoptImportId="import-1" onApply={vi.fn()} />,
    )
    await waitFor(() => expect(getPortfolioImportPreview).toHaveBeenCalledTimes(1))

    // 页面把 URL 上的参数消掉之后，prop 会变空。
    rerender(<PortfolioScreenshotImport mode="create" adoptImportId="" onApply={vi.fn()} />)
    expect(getPortfolioImportPreview).toHaveBeenCalledTimes(1)
    expect(await screen.findByDisplayValue('016067')).toBeTruthy()
  })
```

- [ ] **Step 7: 跑测试确认失败**

Run: `node ./node_modules/.bin/vitest run src/components/PortfolioScreenshotImport.test.tsx`
Expected: FAIL，两个新用例失败（`adoptImportId` 还不存在，预览没被请求）

- [ ] **Step 8: 让导入组件认领链接带来的 import**

在 `frontend/src/components/PortfolioScreenshotImport.tsx`：

1. `Props` 加一行：

```tsx
  /**
   * An import id handed over by a link (the assistant's card). Adopted once: this
   * form did not start that recognition, but the result is the same result.
   */
  adoptImportId?: string
```

2. 函数签名改成 `({ mode, portfolioId, adoptImportId, onApply }: Props)`。

3. `readFollowed` 的守卫放宽：

```tsx
    // An import adopted from a link has no task to watch — the recognition had
    // already finished when the link was offered.
    if (!parsed?.importId) return null
    return { taskId: parsed.taskId ?? '', importId: parsed.importId }
```

4. `followed` 那行下面加认领的 effect：

```tsx
  const adoptedRef = useRef<string>('')
  useEffect(() => {
    if (!adoptImportId || adoptedRef.current === adoptImportId) return
    adoptedRef.current = adoptImportId
    // No task id: the recognition is already done, and the collect effect below asks
    // for the preview whenever there is no task to wait on.
    remember({ taskId: '', importId: adoptImportId })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [adoptImportId])
```

- [ ] **Step 9: 页面把参数交下去**

在 `frontend/src/pages/PortfolioFormPage.tsx`：

1. `react-router-dom` 的 import 加 `useSearchParams`。
2. `PortfolioForm` 里加：

```tsx
  const [params, setParams] = useSearchParams()
  const adoptImportId = params.get('import') ?? ''
  useEffect(() => {
    if (!adoptImportId) return
    // Consumed once. Left in the URL it would re-adopt the import over a form the
    // user has since edited, on every reload.
    const next = new URLSearchParams(params)
    next.delete('import')
    setParams(next, { replace: true })
  }, [adoptImportId, params, setParams])
```

3. 挂载处加一行 prop：

```tsx
          <PortfolioScreenshotImport
            mode={isEdit ? 'edit' : 'create'}
            portfolioId={portfolioId}
            adoptImportId={adoptImportId}
            onApply={applyImportedHoldings}
          />
```

- [ ] **Step 10: 跑测试确认通过**

Run: `node ./node_modules/.bin/vitest run src/components/PortfolioScreenshotImport.test.tsx src/pages/PortfolioFormPage.test.tsx && node ./node_modules/.bin/tsc -b`
Expected: PASS

`PortfolioFormPage.test.tsx` 若因为 `useSearchParams` 缺 router 而报错，用 `MemoryRouter` 包起来——那是新依赖带来的合理改动。

- [ ] **Step 11: 全量回归 + 提交**

Run: `node ./node_modules/.bin/eslint . && node ./node_modules/.bin/vitest run > /tmp/fe-t12.log 2>&1; echo "EXIT=$?"; grep -E "Tests|Test Files" /tmp/fe-t12.log`
Expected: eslint 无输出；`EXIT=0`

```bash
git add frontend/src/lib/assistant-api.ts frontend/src/components/assistant/AssistantDrawer.tsx frontend/src/components/assistant/AssistantDrawerImage.test.tsx frontend/src/components/PortfolioScreenshotImport.tsx frontend/src/components/PortfolioScreenshotImport.test.tsx frontend/src/pages/PortfolioFormPage.tsx
git commit -m "feat(assistant): send a screenshot to the drawer, land on the import it already has

The card cannot be built server-side: when the turn answers, recognition has not run,
so nobody knows yet how many holdings are in the picture. The drawer notices the task
finishing — the same task centre that lets a reload pick the recognition back up —
collects the preview once, and builds the card from it. Collecting twice would replace
rows the user has since typed codes into.

The count and the segmented report both come from the preview verbatim. Inventing a
second count here would be a second answer to one question.

「这是交易记录」 sits next to the progress line while the picture is still in memory,
because a picture with no words can only be guessed at. Pressing it re-reads the same
file as a settlement note and stops waiting on the import. Guessing wrong costs one
recognition and writes nothing.

The deep link lands on the form that already does name-to-code matching, which now
adopts an import id handed to it by a link rather than only the one it started itself.
The page consumes the parameter once: left in the URL it would re-adopt the import over
a form the user had since edited, on every reload."
```

---

### Task 13: 吸掉「问一问」，真机冒烟，记进 README

设计里定的是**抽屉吸掉组合页的「问一问」**，避免两个聊天框共存。组件文件本身留着不动——下一期的账户级问答要复用它，而且它的测试是这套问答唯一的回归网。

这个 task 还包含一次**真机冒烟**：`apply` 那条路不需要任何模型就能跑通，所以它是唯一能在没有 API key 的机器上端到端验证「助手确实走表单同一个 service」的办法。

**Files:**
- Modify: `frontend/src/pages/PortfolioDetailPage.tsx:11,667`
- Modify: `README.md`

**Interfaces:**
- Consumes: 前 12 个 task 的全部产出
- Produces: 无新接口

- [ ] **Step 1: 摘掉挂载点**

在 `frontend/src/pages/PortfolioDetailPage.tsx`：

1. 删掉第 11 行 `import { AskPanel } from '@/components/AskPanel'`。
2. 第 667 行改成（只去掉 `<AskPanel .../>`，其余不动）：

```tsx
        <TabsContent value="overview" className="space-y-4"><OverviewTab holdings={data.holdings} cash={data.cash_amount} portfolioId={id!} /></TabsContent>
```

`frontend/src/components/AskPanel.tsx` 与 `AskPanel.test.tsx` **不删**。

- [ ] **Step 2: 跑测试确认没打破别的**

Run: `export PATH=$HOME/.nvm/versions/node/v20.20.0/bin:$PATH && node ./node_modules/.bin/vitest run src/pages/PortfolioDetailPage.test.tsx src/components/AskPanel.test.tsx && node ./node_modules/.bin/tsc -b`
Expected: PASS。若 `PortfolioDetailPage.test.tsx` 里有断言「总览页有问一问」，删掉那条断言——这正是本 task 要改的行为。`AskPanel.test.tsx` 必须仍然全绿：组件没动。

- [ ] **Step 3: 真机冒烟**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/backend
$HOME/sdk/go1.24.3/bin/go build -o /tmp/market-assistant . && rm -f /tmp/assistant.db*
(PORT=8898 DB_PATH=/tmp/assistant.db REPORTS_DIR=/tmp/assistant-reports ADMIN_PASSPHRASE=smoke-pass-1 /tmp/market-assistant > /tmp/assistant.log 2>&1 &)
sleep 6
TOKEN=$(curl -s -X POST localhost:8898/api/auth/login -H 'Content-Type: application/json' -d '{"passphrase":"smoke-pass-1"}' | python3 -c "import sys,json; print(json.load(sys.stdin)['token'])")
AUTH="Authorization: Bearer $TOKEN"

BOOK=$(curl -s -X POST localhost:8898/api/portfolios -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"name":"冒烟账","description":"","cash_amount":0,"risk_profile":"balanced","holdings":[{"code":"110022","amount":10000}]}' \
  | python3 -c "import sys,json; print(json.load(sys.stdin)['id'])")
echo "book=$BOOK"

# 一条合法提案：不需要任何模型，走的是流水表单那个 service。
curl -s -X POST localhost:8898/api/assistant/apply -H "$AUTH" -H 'Content-Type: application/json' \
  -d "{\"proposal\":{\"kind\":\"add_trade\",\"portfolio_id\":\"$BOOK\",\"trade\":{\"code\":\"110022\",\"side\":\"buy\",\"trade_date\":\"2026-08-19\",\"amount\":1000,\"shares\":250}}}"
echo
# 一条不合法的：应当 200 且带 problems，且什么都没写。
curl -s -X POST localhost:8898/api/assistant/apply -H "$AUTH" -H 'Content-Type: application/json' \
  -d "{\"proposal\":{\"kind\":\"add_trade\",\"portfolio_id\":\"$BOOK\",\"trade\":{\"code\":\"110022\",\"side\":\"buy\",\"trade_date\":\"2026-08-19\",\"amount\":0}}}"
echo
# 应当只有一条流水。
curl -s "localhost:8898/api/portfolios/$BOOK/trades" -H "$AUTH" | python3 -c "import sys,json; d=json.load(sys.stdin); print('trades=', len(d.get('trades') or []))"
# 没配 AI 时聊天应当报错而不是 panic。
curl -s -o /dev/null -w "turn -> %{http_code}\n" -X POST localhost:8898/api/assistant/turn -H "$AUTH" \
  -H 'Content-Type: application/json' -d '{"message":"昨天买了 1000 块 110022"}'
grep -ci panic /tmp/assistant.log
pkill -f market-assistant
```

Expected:
- 第一条 apply：`{"applied":"..."}`（2xx）
- 第二条 apply：200，body 里有 `problems`，且**文案是 domain 原话**
- `trades= 1`——第二条什么都没写
- `turn -> 4xx/5xx`（没配 AI）
- `grep -ci panic` 输出 `0`

任何一条不符就**停下来查**，不要改期望值。

- [ ] **Step 4: 记进 README**

在 `README.md` 的「问一问这个组合 / 标的详情页（2026-08）」小节末尾（`- 接口：` 那行之前）插一行：

```markdown
- **「问一问」已被 AI 助手抽屉吸掉（2026-08）**：组合页不再单独挂一个聊天框，两个聊天入口并存只会让人猜该用哪个。`AskService` 与组件本身都留着——抽屉里的 `ask` 意图直接复用它，账户级问答是下一期。
```

在「会话凭据不再进 URL（2026-08）」之前插入新小节：

```markdown
## AI 助手抽屉：用对话录入和维护数据（2026-08）

录入和维护数据是这个 app 里最重的手工活。抽屉把它变成一句话：截图→持仓、记一笔流水、改持仓里的数、加进观察名单、建一条告警。

- **模型只提案，每笔都要确认**，和 app 现有的每一处写入一致（按行情更新金额、回填成本、恢复备份都是先给 before/after）。确认之后走的是**表单走的同一个 service**，所以助手**没有任何新的写入路径**：同代码多行不许写、分红不加份额、归档账不计入、金额变动 <0.5% 不写、写完刷新当天快照，全部自动生效。这一条由一个扫描测试钉住（assistant 包不允许直接调用 repository），否则它只是「当下恰好如此」。
- **先路由意图，再交给专用抽取器**，而不是一个大 schema 一次调用。这个 app 的抽取准确率来自 prompt 很窄——一个 prompt 里塞五种工具的 schema 会把它拉下来。代价是每轮至少两次模型调用，所以 `/assistant/turn` 有自己的低限额（12/分钟），做法与登录那条一致。
- **提案无状态**：不存服务端，由客户端原样回传，apply 时**重新校验**。因此不需要过期清理和状态表；篡改也无意义（照样是同一套 service、同一个用户作用域）。真正的好处是**提案在确认前可编辑**——模型把 10500 认成 10050，直接在卡片里改。
- **分错意图的代价被架构吃掉**：卡片永远写着「我理解成：xxx」，读歪了一眼看得出，不确认就什么都没发生。**误分类只损失一张废卡。**
- **该由 UI 问的，模型不许猜**：账本不明确时提案里 `portfolio_id` 留空，卡片上是个选择器（归档的账不进选项）。模型猜错账本会把钱记到别人身上。
- **`problems` 不自动纠正**：校验失败时显示 domain 自己那句中文，确认按钮禁用到改对为止。复用原话是为了让助手没法编一句更好听但不准的解释。
- **图片解析是复用，不是新建**：截图导入本来就是「长图切片 → 多模态直读 → 合并去重」跑在任务中心。带图那一轮把图停进同一个 store、排同一个任务，返回 `task_id`/`import_id`；识别完抽屉才给出一张卡片，卡片是**深链**到导入预览——名称→代码的匹配有候选、有置信度、能手填，气泡里重做一遍只会更差。助手**没有自己的异步机制**。
- **路由永不看图片字节**：只被告知「有一张图」，保持一次便宜的纯文本调用。带图而文字沉默时一律当持仓截图（远比交易记录常见），并在卡片上写明这个假设，旁边给一个「这是交易记录」的切换——按下去用一个**新的窄视觉抽取器**把同一张图读成流水。猜错只损失一次识别。
- **失败六种各说各的话**：provider 挂了说「AI 没连上」（**不能**说成「没听懂」，否则宕机看起来像用户表达不清）、JSON 解析失败丢弃整个提案、图片部分失败沿用导入预览自己的分段报告、AI 未配置复用既有那句、图读不出成交说读不出、apply 时账本已删走 service 原错误且不半写。
- **聊天记录只存浏览器**（localStorage，最近 6 轮），不落库、不进备份：一份聊天记录要连带处理保留期、删除口径和备份边界，而抽屉的活是把一件数据录完。
- **明确不做**：删组合/账本、任何管理员操作（一个能改 AI 配置的聊天框是提权面）、定时任务与报表、账户级问答（`ask` 仍是单本账，会明说「这个还答不了」而不是编）。
- 接口：`POST /api/assistant/turn`（JSON 或 multipart）、`POST /api/assistant/apply`。
```

- [ ] **Step 5: 全量回归**

Run: `test -z "$(gofmt -l .)" && $HOME/sdk/go1.24.3/bin/go vet ./... && $HOME/sdk/go1.24.3/bin/go test -count=1 -p 2 ./... 2>&1 | grep -E "^(FAIL|---)"`
Expected: 无输出

Run: `cd /Users/ws.qiu/GolandProjects/personal/market/frontend && export PATH=$HOME/.nvm/versions/node/v20.20.0/bin:$PATH && node ./node_modules/.bin/tsc -b && node ./node_modules/.bin/eslint . && node ./node_modules/.bin/vitest run > /tmp/fe-t13.log 2>&1; echo "EXIT=$?"; grep -E "Tests|Test Files" /tmp/fe-t13.log`
Expected: `EXIT=0`

**两个套件不要并行跑**：一起跑会互相拖到超时，并制造一个假失败。

- [ ] **Step 6: 提交**

```bash
git add frontend/src/pages/PortfolioDetailPage.tsx README.md
git commit -m "feat(assistant): one chat box, and a record of what it is allowed to do

The portfolio page no longer carries its own 「问一问」. Two chat entry points side by
side only make the reader guess which one to use, and the drawer answers everything the
panel did. AskService and the component both stay: the drawer's ask intent reuses the
service, and the panel's tests are the only regression net that answering has.

The README records the two claims worth checking later. The assistant has no write path
of its own — every confirmed proposal goes through the service the corresponding form
calls, which a scanning test keeps true rather than merely currently true. And a
misclassification cannot write: the card always says what the app understood, so
reading 「改一下金额」 as a trade costs a glance instead of a wrong row."
```
