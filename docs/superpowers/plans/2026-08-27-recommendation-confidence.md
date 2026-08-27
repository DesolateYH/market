# 调仓目标置信度 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 调仓建议的每个目标仓位带上 0-100 的置信度并在界面显示，同时在写入时记下累计净值与交易日，使将来可以结算。

**Architecture:** 一个可空字段贯穿 domain → 迁移 → repo → 提示词 → 服务端钳制 → UI。置信度与入场净值都用指针/可空列，因为「缺失」与「0」是两种不同的说法。不新建任何服务、不改执行行为。

**Tech Stack:** Go 1.25 / sqlite（modernc，纯 Go）/ embed 迁移；React 19 / TypeScript / vitest

设计文档：`docs/superpowers/specs/2026-08-27-recommendation-confidence-design.md`

## Global Constraints

- **缺失绝不写成 0。** `Confidence *int`、`EntryNav *float64`、SQL 列可空。`entry_nav` 存 0 会被当成除数，把无法评判的基金报成 +∞%（见 `020_industry_pick_entry_nav.sql`）。
- **迁移文件名** `027_recommendation_target_confidence.sql`，放 `backend/internal/infrastructure/db/migrations/`。迁移器 `//go:embed migrations/*.sql` + `fs.ReadDir` 自动发现并按文件名排序，**不需要在任何地方登记**。
- **`is_new_sector` 一起补上落库。** 它现在算出来就丢，落在同一个 INSERT / SELECT / 迁移里。
- **不改**：执行行为（金额、`Executable`）、行业选基那条线的回测、报告那次调用的提示词指令。
- 后端：`PATH="$HOME/sdk/go1.24.3/bin:$PATH"`，在 `backend/` 下跑。
- 前端：`PATH="/Users/ws.qiu/.nvm/versions/node/v20.20.0/bin:$PATH"`，在 `frontend/` 下跑，vitest 用 `./node_modules/.bin/vitest`，类型检查用 `npx tsc -b`（**不是** `--noEmit`，根 tsconfig 是 references，`--noEmit` 检查零个文件）。

---

### Task 1: 字段、迁移、落库往返

**Files:**
- Modify: `backend/internal/domain/recommendation.go`（`RecommendationTarget`）
- Create: `backend/internal/infrastructure/db/migrations/027_recommendation_target_confidence.sql`
- Modify: `backend/internal/infrastructure/repository/recommendation_repo.go`（`replaceTargets`、`targetsFor`）
- Test: `backend/internal/infrastructure/repository/recommendation_confidence_test.go`（新建）

**Interfaces:**
- Produces:
  ```go
  // domain.RecommendationTarget 新增
  Confidence   *int     `json:"confidence,omitempty"`
  EntryNav     *float64 `json:"entry_nav,omitempty"`
  EntryNavDate string   `json:"entry_nav_date,omitempty"`
  ```

- [ ] **Step 1: 写失败的测试**

`TestRecommendationTargetsRoundTripConfidenceAndEntryNav` —— 存两个 target：一个带 `Confidence=85 / EntryNav=1.2345 / EntryNavDate="2026-08-27" / IsNewSector=true`，一个三者全缺。读回来断言：

- 第一个四项全保真；
- **第二个的 `Confidence` 与 `EntryNav` 仍然是 nil，不是指向 0 的指针**——这条是整个指针决定的全部理由；
- 第一个的 `IsNewSector` 为 true（今天读回来是 false，因为压根没落库）。

参照 `internal/infrastructure/repository/` 下现有测试的建库方式。

- [ ] **Step 2: 跑测试确认失败**

`go test ./internal/infrastructure/repository/ -run TestRecommendationTargetsRoundTrip -v`
Expected: FAIL —— 字段 undefined。

- [ ] **Step 3: 实现**

domain 加三个字段，注释写明「为什么是指针」。

迁移：

```sql
-- 027_recommendation_target_confidence.sql
-- 调仓建议的每个目标仓位过去都长得一样确定：一个建立在三类证据互相印证之上，一个
-- 只有单一信号，界面上并列着无从分辨。分析判断那条线早就有 confidence，且记分卡按
-- 档位拆分准确率——「如果高置信度一档反而更不准，说明这套分析在最有把握的时候错得
-- 最多」。这就是这个字段存在的理由，它只有能被检验才有价值。
--
-- 而检验需要一个只在生成那一刻存在的数字：入场时的累计净值。行情快照跑完就丢，
-- 第二天再读这条 run 已无法还原（同 020_industry_pick_entry_nav.sql 的教训）。
-- 结算机制是下一轮的事，但这两列今天就得开始写，否则这期间的建议永远评不了。
--
-- 三列都可空 = 未知。entry_nav 存 0 比缺失危险得多：0 会被当成真实价格去做除数，
-- 把一只无法评判的基金报成 +∞% 的神来之笔。历史行保持 NULL。
--
-- is_new_sector 是顺手补的：validateTargets 一直在算它，却从来没落库——INSERT 的列
-- 清单、SELECT、006 建表三处都没有——所以「新领域」徽章只在生成后那一次响应里出现，
-- 重开这条 run 就消失。历史行默认 0 = 不显示徽章，与今天的行为完全一致。
ALTER TABLE recommendation_target ADD COLUMN confidence INTEGER;
ALTER TABLE recommendation_target ADD COLUMN entry_nav REAL;
ALTER TABLE recommendation_target ADD COLUMN entry_nav_date TEXT;
ALTER TABLE recommendation_target ADD COLUMN is_new_sector INTEGER NOT NULL DEFAULT 0;
```

`replaceTargets` 的 INSERT 加四列，值分别是 `target.Confidence`（`*int` 直接给 driver，nil → NULL）、`target.EntryNav`、`nullString(target.EntryNavDate)`、`boolInt(target.IsNewSector)`。

`targetsFor` 的 row 结构改成可空类型（`*int` / `*float64` / `sql.NullString` 或 `*string`），SELECT 加四列，回填时保持 nil。

- [ ] **Step 4: 跑测试确认通过**

`go test ./internal/infrastructure/repository/ ./internal/domain/ -count=1`
Expected: ok

- [ ] **Step 5: 提交**

```bash
git add backend/internal/domain/ backend/internal/infrastructure/db/ backend/internal/infrastructure/repository/
git commit -m "feat(recommendation): persist confidence, entry nav and is_new_sector on targets"
```

---

### Task 2: 提示词

**Files:**
- Modify: `backend/internal/infrastructure/ai/recommendation_structurer.go`
- Test: `backend/internal/infrastructure/ai/recommendation_prompt_confidence_test.go`（新建）

**Interfaces:**
- Consumes: `domain.RecommendationTarget.Confidence`（Task 1）

- [ ] **Step 1: 写失败的测试**

`TestRecommendationTargetsPromptAsksForConfidence` —— 断言 `buildRecommendationTargetsPrompt` 的输出同时包含：

- 字段清单里的 `confidence`（断言子串 `target_weight, confidence, reason`，锁住它在字段清单里而不是随便某处出现）；
- 「必须按证据强弱拉开差距」。

`TestRecommendationReportPromptDoesNotAskAboutConfidence` —— 断言报告那次调用的提示词**不**包含「拉开差距」。报告的第一条规矩是不要改动已定仓位，让它论述把握大小会引它重新讨论。

- [ ] **Step 2: 跑测试确认失败**

`go test ./internal/infrastructure/ai/ -run TestRecommendation.*Confidence -v`
Expected: FAIL

- [ ] **Step 3: 实现**

约束 3 改成：

```
3. targets 每项字段为 code, name, target_weight, confidence, reason, risk_note, is_new；
```

在约束 15 之后加第 16 条：

```
16. confidence 是 0-100 的整数，表示你对这条目标仓位的把握。**必须按证据强弱拉开差距**：景气度、资金面、当前位置三类证据互相印证的给 80 以上；只有单一信号、或信号互相矛盾的给 60 以下。所有目标都给同一个数值，等于没有给。
```

报告提示词不动。

- [ ] **Step 4: 跑测试确认通过**

`go test ./internal/infrastructure/ai/ -count=1`
Expected: ok（`TestACPAnalyzerAppliesModelConfigOption` 等 fake-agent 测试在满并发下偶发 3s 超时，单跑复验）

- [ ] **Step 5: 提交**

```bash
git add backend/internal/infrastructure/ai/
git commit -m "feat(recommendation): ask the model how sure it is, and to spread the answers"
```

---

### Task 3: 服务端钳制与入场净值捕获

**Files:**
- Modify: `backend/internal/application/recommendation_service.go`（`validateTargets`）
- Test: `backend/internal/application/recommendation_confidence_test.go`（新建）

**Interfaces:**
- Consumes: `domain.RecommendationTarget`（Task 1）；`s.validator.ValidateFundOrETF` 返回的 `domain.AssetQuote`

- [ ] **Step 1: 写失败的测试**

用现有 `recommendation_service_test.go` 里的 stub validator（返回可控 `domain.AssetQuote`）：

- `TestValidateTargetsClampsConfidenceIntoRange` —— 输入 -5 与 150，断言变成 0 与 100。
- `TestValidateTargetsLeavesAbsentConfidenceAbsentAndWarnsOnce` —— 两个 target 都没给 confidence，断言两者 `Confidence == nil`，且 warnings 里**恰好一条**含「没给置信度」并写明只数 2。
- `TestValidateTargetsCapturesEntryNavFromTheValidatorQuote` —— stub 返回 `AccumulatedNetValue: "1.2345", Date: "2026-08-27"`，断言 `*EntryNav == 1.2345` 且 `EntryNavDate == "2026-08-27"`。
- `TestValidateTargetsLeavesEntryNavAbsentWhenTheQuoteHasNone` —— stub 返回 `AccumulatedNetValue: ""`，断言 `EntryNav == nil`（**不是指向 0**）且 `EntryNavDate == ""`。
- `TestValidateTargetsLeavesEntryNavAbsentWhenTheNavIsUnparseable` —— `AccumulatedNetValue: "--"`（行情源确实会返回这个），断言同上。

- [ ] **Step 2: 跑测试确认失败**

`go test ./internal/application/ -run TestValidateTargets -v`
Expected: FAIL

- [ ] **Step 3: 实现**

在 `validateTargets` 的循环里，紧接 `target.Code = domain.NormalizeCode(target.Code)` 之后钳制：

```go
// Clamp rather than reject: a model that answers 150 has still ranked this
// target above the others, and throwing the whole target away over a
// formatting slip would cost a position for nothing.
if target.Confidence != nil {
	c := *target.Confidence
	if c < 0 {
		c = 0
	}
	if c > 100 {
		c = 100
	}
	target.Confidence = &c
}
```

在 `target.Validated = true` 且拿到 `quote` 之后（`quote.Name` 那段附近）：

```go
// Captured here because this is the only moment it exists: the quote goes out
// of scope with the run, and a target written without it can never be settled.
// Absent stays absent — a zero net value would later be used as a divisor and
// report an unevaluable fund as a +∞% triumph.
if nav, err := strconv.ParseFloat(strings.TrimSpace(quote.AccumulatedNetValue), 64); err == nil && nav > 0 {
	target.EntryNav = &nav
	target.EntryNavDate = quote.Date
}
```

循环外累计 `missingConfidence` 计数，非零时追加一条 warning：

```go
if missingConfidence > 0 {
	// One line rather than one per target: this exists so a prompt regression
	// that stops producing the field is visible, not so every row nags.
	warnings = append(warnings, fmt.Sprintf("AI 有 %d 只标的没给置信度", missingConfidence))
}
```

只统计非空代码的 target（空代码那条已经有自己的 warning）。

- [ ] **Step 4: 跑测试确认通过**

`go test ./internal/application/ -count=1`
Expected: ok

- [ ] **Step 5: 提交**

```bash
git add backend/internal/application/
git commit -m "feat(recommendation): clamp the confidence, and capture the entry nav while the quote exists"
```

---

### Task 4: 前端显示

**Files:**
- Create: `frontend/src/components/ConfidenceBar.tsx`
- Modify: `frontend/src/components/VerdictPanel.tsx`（改为引用抽出的组件）
- Modify: `frontend/src/lib/recommendation-api.ts`（或 target 类型所在文件，先 grep 确认）
- Modify: `frontend/src/components/RecommendationTab.tsx`
- Test: `frontend/src/components/RecommendationTab.test.tsx`

**Interfaces:**
- Produces: `export function ConfidenceBar({ value }: { value: number })`
- Consumes: `RecommendationTarget.confidence?: number`

- [ ] **Step 1: 写失败的测试**

`RecommendationTab.test.tsx` 追加两条：

- `it('shows how sure the model was about each target')` —— target 带 `confidence: 85`，断言屏幕上出现 `置信度 85`。
- `it('says nothing when the model gave no confidence')` —— target 不带 confidence，断言 `screen.queryByText(/置信度/)` 为 null。**不能显示「置信度 0」——那是替模型说一句它没说过的话。**

- [ ] **Step 2: 跑测试确认失败**

`./node_modules/.bin/vitest run src/components/RecommendationTab.test.tsx`
Expected: FAIL

- [ ] **Step 3: 实现**

`ConfidenceBar.tsx` —— 把 `VerdictPanel.tsx:27-36` 那个函数原样搬出来并导出，注释写明为什么共用（两个界面上的「置信度」必须长得一样，否则读者会以为是两种不同的东西）。`VerdictPanel.tsx` 删掉本地定义、改成 import。

`recommendation-api.ts` 的 target 类型加 `confidence?: number`（以及 `entry_nav?: number` / `entry_nav_date?: string`，界面不用但类型要跟后端一致）。

`RecommendationTab.tsx` 中间那一列的最前面：

```tsx
{target?.confidence != null ? <ConfidenceBar value={target.confidence} /> : null}
```

用 `!= null` 而不是真值判断：`confidence: 0` 是模型明确表达的「毫无把握」，必须显示。

- [ ] **Step 4: 跑测试确认通过**

`./node_modules/.bin/vitest run src/components/ && npx tsc -b`
Expected: PASS + tsc 静默

- [ ] **Step 5: 提交**

```bash
git add frontend/src/
git commit -m "feat(web): show how sure the model was about each rebalance target"
```

---

### Task 5: 全量验证与部署

- [ ] **Step 1: 后端全量**

```bash
cd backend && PATH="$HOME/sdk/go1.24.3/bin:$PATH" go build ./... && \
  PATH="$HOME/sdk/go1.24.3/bin:$PATH" go test ./... -count=1 && \
  PATH="$HOME/sdk/go1.24.3/bin:$PATH" gofmt -l internal/
```
Expected: 全 ok，gofmt 无输出。ai 包的 fake-agent 测试在满并发下偶发 3s 超时，单跑复验。

- [ ] **Step 2: 前端全量**

```bash
cd frontend && npx tsc -b && npm run lint && ./node_modules/.bin/vitest run --maxWorkers=3
```
Expected: 全绿。`DashboardPage` 那条 15s 超时在满并发下偶发，单跑复验。

- [ ] **Step 3: 迁移预演**

迁移是 `ALTER TABLE ADD COLUMN`，sqlite 支持且不重写表，但**部署前必须确认它在生产库的副本上真的能过**——线上库已有数据，且 `recommendation_target` 的主键是 `(run_id, code)`。

```bash
ssh root@example.com 'cp /var/lib/docker/volumes/market_market-data/_data/app.db /tmp/premigrate.db'
```
然后用容器内的 sqlite 或一个临时 Go 程序对 `/tmp/premigrate.db` 跑一次 `Migrate`，断言 exit 0 且四列存在。**不要**对生产库直接试。

- [ ] **Step 4: 部署**

按 `.claude/skills/deploy` 走：tar 同步 → 查孤儿文件 → 服务器端 `setsid nohup docker compose up -d --build` → 轮询 `/tmp/deploy.done` 与 `EXIT_0` → `curl` 验活 → 查后端日志确认迁移 027 已应用。

- [ ] **Step 5: 推 origin master**

```bash
https_proxy=http://127.0.0.1:7890 http_proxy=http://127.0.0.1:7890 git push origin master
```

---

## 自查

**Spec 覆盖：** 数据模型 → Task 1；提示词 → Task 2；服务端钳制与净值捕获 → Task 3；UI → Task 4；`is_new_sector` → Task 1；六节测试清单 → 各 Task 的 Step 1；两条已知局限是文档陈述，无需任务。

**类型一致性：** `Confidence *int` / `EntryNav *float64` / `EntryNavDate string` 在 domain、repo row、SQL 三处对齐；TS 侧 `confidence?: number` 与 `omitempty` 对齐（缺失即 `undefined`，故 UI 用 `!= null`）。

**一处计划外的额外验证：** Task 5 Step 3 的迁移预演不在 spec 里，但线上库有数据，直接上线一个没试过的 `ALTER TABLE` 不值当。
