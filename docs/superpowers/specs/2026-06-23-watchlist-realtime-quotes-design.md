# 观察名单实时报价 + 点击跳分析（设计文档）

- 日期：2026-06-23
- 分支：feat/frontend-modernization
- 状态：已评审通过，待实现

## 背景与问题

`观察名单`（`/watchlists`）当前是一个纯 CRUD 的代码清单：用户填名称 + 一串代码，页面把代码渲染成灰色小标签（chip），可整体删除。它和其它任何模块都不联动——不能分析、不能告警、不显示行情。整段前端 grep 确认 `watchlist` 仅出现在它自己的页面与导航项中。

后果：这是一个"断头路"功能。用户存了代码进去却无事可做，无法形成心智模型，因此"看不懂这个模块是什么"。

## 目标

给观察名单一个真实"出口"，让它从死清单变成可用的盯盘工具：

1. 每个标的展示**实时报价 + 涨跌幅**。
2. 点击标的可**跳到快速分析**（代码预填），承接"我要不要买它"的场景。

非目标（本次明确不做）：
- 不新增后端批量报价接口（YAGNI，名单变大再说）。
- 不动 `note` 字段、不做自动定时刷新、不改告警/调度等其它模块。
- 不做纯文案/空状态层面的优化（属另一条线）。

## 现有可复用能力（已核实）

- 后端已有报价接口：`GET /api/assets/quote?code=<code>&tushare_token=<token>` → 返回 `domain.AssetQuote`（`/api/fund/info` 为同一 handler）。失败时返回 HTTP 非 200（`writeMappedError`），而非 `AssetQuote.error` 字段。
- 报价字段随资产类型异构：
  - 基金（EastMoney）：`net_value`、`estimate_value`、`estimate_growth`、`date`
  - 美股（Yahoo）：`price`、`currency`、`close`
  - A股（TuShare）：`close`、`trade_date`、`pct_chg`
- A股报价需要 `tushare_token`（来自 `settings.ai_config.tushare_token`）；基金、美股不需要。
- 前端 `src/types.ts` 已有 `AssetQuote` 类型，但**尚无任何调用 `/assets/quote` 的封装**——这是前端首次主动拉实时行情。
- `useSearchParams` 在 `src/pages/PortfolioDetailPage.tsx` 已有先例，可沿用做快速分析预填。
- 前端 API 客户端统一用 axios，`baseURL = import.meta.env.VITE_API_BASE_URL ?? '/api'`。

## 方案选型

**方案 1（采纳）｜前端逐个并发拉取（`useQueries`）**
- 名单页对每个代码并发发一个 `GET /assets/quote` 请求；每个代码一个独立查询，独立的加载/数据/错误状态，天然契合"按行显示 `需配置 token`"。
- 零后端改动。

**方案 2（不采纳）｜后端批量报价接口 `POST /api/quotes/batch`**
- 减少往返，但需改后端 + 补测试，且单行错误信息要在批量响应中逐项返回，复杂度上移。

已知约束：后端路由有 `60 次/分钟` 限流（`simpleRateLimit(60, time.Minute)`）。方案 1 是"每代码一请求"，名单很大（约 30+ 标的）叠加刷新时可能触顶。一般观察名单规模较小，按 YAGNI 先走方案 1，将来名单确实变大再引入批量接口。

## 详细设计

### 文件改动清单

| 文件 | 动作 | 内容 |
|---|---|---|
| `frontend/src/lib/quote-api.ts` | 新增 | `getQuote(code, tushareToken?)` → `AssetQuote`，复用 axios `/api` 客户端 |
| `frontend/src/lib/quote-display.ts` | 新增 | 纯函数：从异构 `AssetQuote` 派生统一的「显示价格」+「涨跌幅」+「方向」 |
| `frontend/src/pages/WatchlistsPage.tsx` | 修改 | 标的从 chip 改为「一行报价」；`useQueries` 并发拉报价；页面级刷新按钮；行点击跳分析 |
| `frontend/src/pages/QuickAnalyzePage.tsx` | 修改 | 读 `?code=` 预填 holdings |

### 模块边界

- `quote-api.ts`：只负责 HTTP 调用。输入 `code` + 可选 `tushareToken`，输出 `AssetQuote`。无 UI、无格式化逻辑。
- `quote-display.ts`：纯函数，无副作用、无网络。输入 `AssetQuote`，输出展示用的归一结构（见下）。可被独立单测。
- `WatchlistsPage`：编排——取 settings token、`useQueries` 拉报价、渲染行、处理点击与刷新。
- `QuickAnalyzePage`：仅新增"从 URL 预填代码"的初始化逻辑，其余不变。

### `quote-display.ts` 归一结构

```ts
type QuoteDisplay = {
  label: string          // 显示用：name || code
  value: string | null   // 价格/净值，已带货币或格式；无则 null
  changePct: number | null   // 涨跌幅百分比；无则 null
  direction: 'up' | 'down' | 'flat' | null
}
```

派生规则（按资产类型择优取值）：
- 价格：优先 `price`（美股）→ `close`（A股）→ `estimate_value`/`net_value`（基金）。
- 涨跌幅：优先 `pct_chg`（A股）→ `estimate_growth`（基金，字符串需转数字）→ 由 `price`/`close` 计算（美股，若两者都有）。
- 方向：`changePct > 0` 为 `up`，`< 0` 为 `down`，`== 0` 为 `flat`，无值为 `null`。

### 数据流

1. 名单页 `useQuery(['settings'])` 取 `ai_config.tushare_token`（可能为空字符串）。
2. 收集页面上所有标的 `code`，用 `useQueries` 并发拉取：
   - `queryKey: ['quote', code, token]`
   - `queryFn: () => getQuote(code, token)`
   - `staleTime: 30_000`（返回后 30s 内不重复拉）
3. 每行根据其查询状态渲染（loading / 成功 / 失败）。
4. 点击行 → `navigate('/quick-analyze?code=' + encodeURIComponent(code))`。
5. 快速分析页 `useSearchParams().get('code')` → 初始化 holdings 为 `[{ code, amount: '' }]`（无 code 时保持原 `[{ code: '', amount: '' }]`）。

### UI（红涨绿跌，A股惯例）

每个标的从小标签改为一行：`label | value | changePct(带方向与颜色)`。

```
600519 贵州茅台        ¥1,680.00      +1.23% ▲   (红)
NVDA                  $120.50        -0.45% ▼   (绿)
000001 (无 token)      需配置 token →            (灰, 链接到 /settings)
```

- 整行可点击（hover 高亮）跳分析；删除按钮保持在卡片标题处不变。
- 加载中该行显示轻量加载态（骨架或「加载中」）。
- 页面标题旁放「刷新行情」按钮 → `queryClient.invalidateQueries({ queryKey: ['quote'] })` 重拉全部。

### 错误处理（按确认的方案 A）

- 报价查询 reject（HTTP 非 200）→ 该行进入错误态。
- 判定：若 `token` 为空 **且** 代码匹配 `/^\d{6}$/`（A股 6 位数字）→ 显示灰色「需配置 token」+ 跳 `/settings` 链接；否则显示「获取失败」。
- 基金/美股不受 token 影响。
- 单行失败相互隔离，不影响其它行与列表本身。

### 测试（vitest，沿用现有 `*.test.tsx` 模式）

- `quote-display`：基金 / 美股 / A股 三种 `AssetQuote` 形状各派生正确的 value、changePct、direction；缺字段时降级为 null。
- `quote-api`：`getQuote` 命中正确 URL 与 query 参数（`code`、`tushare_token`）。
- `WatchlistsPage`：
  - 成功渲染报价行（value + changePct）。
  - 无 token 时 A股代码行显示「需配置 token」与 `/settings` 链接。
  - 点击行跳转 `/quick-analyze?code=<code>`。
- `QuickAnalyzePage`：`?code=600519` 时 holdings 预填该代码、金额为空。
