# 把组合分析报告压成「一句结论 + 几条依据」

2026-08-27

## 问题

组合分析报告是一整篇 Markdown，页面上永远全展开。用户要的只有两样：怎么调整，以及支撑它的简单事实依据。现在要读完五段才能拼出这两样，于是干脆不读。

长文案有两个源头，两个都得改：

- **prompt 逼它长。** `prompt.go:10` 的 `portfolioAnalysisSystemPrompt` 要求五段（持仓结构、数据质量、主要风险、观察清单、免责声明），没有任何一句"结论先行"的要求，也没有任何字数上限。深度分析更长：`debate.go` 的裁决 prompt 要求**七**段，多出分歧点与共识点。
- **前端全展开。** `ReportPanel.tsx:119` 把整个字符串丢给 `ReactMarkdown`，没有任何折叠。

「怎么调整」其实已经有地方了：`AnalysisRunDetailPage` 在报告**上方**已经渲染 `VerdictPanel`——动作、置信度、理由、关键假设都在。真正压在下面挡路的是这篇长报告。

## 目标

- 打开报告页，第一屏就是一句话结论加 3–5 条带数字的依据。
- 其余各段默认收起，想深挖点开就有。
- 依据的可信度不因为变短而下降：数字必须带口径。
- 老报告不迁移、不失真。

## 非目标

- 不动调仓建议、资讯摘要、助手回答、基金发现的文案。用户只点了这一处。
- 不动 DB schema，报告仍然是一个 Markdown 字符串。没有迁移。
- 不做折叠状态记忆、"全部展开"按钮、精简/完整全局开关。

## 一、报告的新契约（两套 prompt 同一形状）

`prompt.go` 的标准报告与 `debate.go` 的裁决报告改成同一个输出形状：

```markdown
科技链穿透后占 42%，已超 30% 阀值，是这本组合现在最大的单一风险。

- 科技链占 42%（阀值 30%，穿透覆盖率 58%）
- 前三大基金重仓重叠 61%
- 3 只基金未能穿透，是看不见而非没有暴露
- 019005 近 1 月 +18%，距近期高点 -2%

## 持仓结构与集中度
...
```

硬规则：

1. **结论行与依据 bullets 必须出现在任何 `##` 标题之前。** 前端靠这一条拆段，所以它是格式要求里唯一不能软化的。
2. 结论行一句话、≤40 字，是**组合层判断**，不给买卖动作。买卖归 `VerdictPanel` 和调仓建议页；同一屏出现两套口径不同的买卖建议比长文案更糟。
3. 依据 3–5 条，每条 ≤30 字，**必须带数字与口径**。「集中度偏高」不合格，「科技链占 42%（阀值 30%）」合格。
4. 每个 `##` 段落 ≤150 字，bullet 优先于成段散文。
5. 现有的限定语约束**一条不动**：覆盖率写在结论旁、字段缺失≠0、`uncovered_funds` 只能说"未能穿透"、`look_through` / `industry_mix` / `ledger` 缺失时的三条 absent note 原样保留。压字数最容易压掉的就是这些限定语，而它们正是"事实依据"可信的原因。
6. 裁决 prompt 的分歧点与共识点保留为两个 `##` 段——它们是深度分析的全部价值，不能为了短而合并掉。

### 顺带删掉 prompt 里的免责声明

`prompt.go:17` 和 `debate.go:152` 各要求 AI 写一句固定免责声明。这句话每次一模一样，是模型最不该花 token 的地方，而且三条下游通道各自都已经有了：

- 界面：`AIDisclaimer.tsx`，`ReportPanel` 每次都渲染；
- 定时报表：`reportgen/report.go:228` 的 `Disclaimer` 常量。

同一个仓库里 `ask.go:48` 和 `ask_account.go:36` 早就写了「结尾不需要免责声明，界面上已经有了」——这两处只是漏了。删掉即与既有约定一致。

唯一的缺口是 `report-export.ts`：复制和下载导出的是裸 Markdown，会离开这个应用。所以导出时追加同一句免责声明，`AIDisclaimer` 的文案提成一个共用常量，全应用只有一处措辞。

## 二、前端：拆段与折叠

新增 `frontend/src/lib/report-sections.ts`：

```ts
export type ReportSection = { title: string; body: string }
export function splitReport(md: string): { lead: string; sections: ReportSection[] }
```

按**行首** `## ` 拆，`lead` 是第一个 `## ` 之前的全部内容。一条规则覆盖三种输入，不做版本判断：

| 输入 | lead | 结果 |
|------|------|------|
| 新格式报告 | 结论行 + 依据 bullets | 结论常显示，四段折叠 |
| 老报告（开头直接是 `## 当前持仓结构`） | 空 | 全部折叠，没有结论行 |
| 完全没有 `##` 的报告 | 整篇 | 全展开，不折叠 |

第三行是兜底：模型不守格式时，宁可全展开，绝不把内容藏没。第二行让所有历史报告免迁移。

`ReportPanel.tsx` 的完成态改成：`lead`（常显示）→ 每个 section 一个 `<details>`，`summary` 是段标题 → `AIDisclaimer`。折叠用 `<details>` 而不是自己写 state，沿用 `DebatePanel.tsx:36` 已有的惯例，也顺带白拿浏览器的页内查找与键盘可达性。

复制与下载仍然导出**原始全文**，与屏幕上折了什么无关。

## 三、影响面

改：

- `backend/internal/infrastructure/ai/prompt.go`
- `backend/internal/infrastructure/ai/debate.go`
- `frontend/src/lib/report-sections.ts`（新增）
- `frontend/src/components/ReportPanel.tsx`
- `frontend/src/components/AIDisclaimer.tsx`（提出共用常量）
- `frontend/src/lib/report-export.ts`（导出追加免责声明）

不改：DB、API、domain、任何 handler。`run.report` 的类型和含义都没变。

`ReportPanel` 有三个使用者，全部自动生效：`AnalysisRunDetailPage`、`PortfolioAnalyzePage`、`QuickAnalyzePage`。移动端是同一份前端，也一起生效。

## 测试

**`report-sections.test.ts`**

- 新格式：`lead` 拿到结论行与 bullets，`sections` 四段、标题正确。
- 老格式（首行即 `##`）：`lead` 为空，全部进 `sections`。
- 无 `##`：整篇进 `lead`，`sections` 为空。
- `###` 子标题跟着所属的 `##` 段走，不另起一段。
- 行中间出现的 `##`（如表格单元格里）不触发拆段。

**`ReportPanel.test.tsx`**

- 结论行默认可见；段落正文默认**不**可见，点开段标题后可见。
- 老格式报告：没有结论行，但每段标题都在。
- 现有的复制断言更新为「全文 + 免责声明」。

**`prompt_test.go` / `debate_test.go`**

- 两个 prompt 都要求结论行出现在标题之前。
- 两个 prompt 都**不再**要求固定免责声明。
- 现有的限定语断言（覆盖率、缺失≠0、absent note）全部保留通过。

**手动验证**：跑一次标准分析和一次深度分析，确认模型真的把结论行放在第一个 `##` 之前，并且依据里带数字。

## 交付顺序

1. `report-sections.ts` + 单测（纯函数，先立住契约）
2. `AIDisclaimer` 提常量 + `report-export.ts` 追加免责声明 + 测试更新
3. `ReportPanel.tsx` 折叠 + 测试
4. `prompt.go` 新契约 + 测试
5. `debate.go` 裁决 prompt 新契约 + 测试
6. 全量验证（前端 vitest + tsc + 后端 go test）→ 真实跑一次分析确认格式
