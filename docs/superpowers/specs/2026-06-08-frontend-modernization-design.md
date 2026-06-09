# 设计：AI 基金分析系统 · 前端现代化与易用性改造

> 本文是改造的 **设计/规格（spec）**。范围限定前端（`frontend/`），后端不改动。落地时由 writing-plans 拆成实施计划。

## Context

当前系统是"单用户本地投资组合分析工作台"（见 `README.md`），已建到 Phase 5：设置中心、多组合、调度、告警、绩效/仪表盘、报表系统。前端栈为 React 19 + Vite + Tailwind 3 + Radix/CVA/lucide-react，已引入 TanStack Query、react-hook-form、zod、recharts、zustand。共约 25 个页面，左侧固定侧边栏导航。

功能已经齐全，但**视觉与交互停留在"能用"层面**，与现代金融工具的观感和易用性有差距。本次目标：**在不改后端、不大改 IA 的前提下，统一视觉语言、补齐现代交互、把 3 个高频流程做顺手。**

### 现状短板（已确认）

1. **手机/平板无导航** —— 侧边栏 `hidden md:block`，小屏完全无法跳转页面。
2. **设计 token 定义了却没用** —— `index.css` 已声明 shadcn 风 CSS 变量（`--primary`/`--card`…），但组件硬编码 `slate-*`/`indigo-*`，无法统一换肤。
3. **无深色模式** —— `tailwind.config.js` 配了 `darkMode: 'class'`，但缺 `.dark` 配色。
4. **状态很"裸"** —— 加载是纯文字"加载中…"，错误是"加载失败"，空态是灰字"暂无"；无骨架屏、无 toast、无重试。
5. **视觉层级偏平** —— 强调色随手用，缺乏统一的卡片/间距/层次。

## Goals / Non-Goals

### Goals
- 统一视觉语言：**克制专业**风格（浅色为主、留白充足、靛蓝单一强调色），全站走 CSS token。
- 金融语义色统一：**红涨绿跌**，一处定义、全站一致。
- 补齐现代交互基础：**深色模式**、**手机导航**、**骨架屏 / toast / 空态 / 错误态**。
- 把 3 个高频流程做顺手：**仪表盘**、**组合详情**、**发起分析/快速分析**。
- 现有自动化测试不破，新增组件/页面有测试覆盖。

### Non-Goals
- 不改后端、不加新接口（纯前端改造）。
- 不重排信息架构、不合并导航分组（IA 基本保持）。
- 不做命令面板/全局搜索、PDF、国际化、图表库替换、组件库整体迁移、Storybook。
- 调度/告警/报表/观察名单/设置/通知 **不做结构性重设计**，仅继承新组件与配色。

## 设计决策（已与用户确认）

| 决策点 | 选择 |
|---|---|
| 改造力度 | B：抛光 + 关键交互重构 |
| 整体视觉风格 | ① 克制专业（浅色 + 留白 + 靛蓝强调色） |
| 涨跌配色 | **红涨绿跌（固定，不提供切换）** |
| 深色模式 | **跟随系统 + 可手动覆盖**，选择持久化，顶栏 + 设置页均可切 |
| Toast 库 | 新增 `sonner`（约 5kb、现代、无障碍）—— 唯一新增依赖 |
| 实施策略 | 增量原地重构，不换框架 |

## 设计系统基础

### 配色与 token
- 把组件从硬编码 `slate-*`/`indigo-*` 改为走 `index.css` 的 CSS token；主色 `--primary` = 靛蓝（indigo-600 系），中性色沿用 slate 色阶。
- `index.css` 补 `.dark` 配色块，使所有走 token 的组件深色模式一处生效。
- **新增金融语义 token**：`--up`（红）、`--down`（绿），并在 `tailwind.config.js` 暴露为 `up`/`down` 颜色。
- 改造重点是**共享原语（Card/Button/Input/布局/页面框架）+ 3 个高频页面**走 token 干净、深色正确；其余页面做到不破、配色继承即可，不强求逐行 token 化。

### 深色模式（ThemeProvider）
- 三态：`system`（默认）/ `light` / `dark`，持久化到 `localStorage`（key 如 `theme`）。
- 默认跟随系统 `prefers-color-scheme`；用户手动覆盖后记住选择。
- 顶栏放快捷切换钮（日/月图标循环三态或下拉），**设置页**也提供同一选项（满足"记到设置里"的语义）。
- 通过给 `<html>` 加/去 `.dark` class 实现（配合 Tailwind `darkMode: 'class'`）。

### 金融语义组件
- `<Delta value={n} />`：按数值正负自动上色（**正=红 `--up`，负=绿 `--down`，零=中性**），统一箭头/正负号/百分号格式。全站涨跌数字改用它。
- 提供 `gainLossClass(value)` 辅助函数供表格等非组件场景使用。

### 状态原语（新增可复用组件）
- `<Skeleton>`：骨架屏，替代纯文字"加载中…"。
- `<EmptyState icon title hint action?>`：统一空态，替代灰字"暂无"。
- `<ErrorState onRetry>`：统一错误态，带重试，替代"加载失败"。
- `<PageHeader title subtitle? actions?>`：统一页头（标题 + 副标题 + 右侧操作区）。
- Toast：用 `sonner`，在所有增删改/保存/下载等 mutation 成功或失败时给反馈；接入 TanStack Query 的错误回调。

### 布局与导航（响应式）
- `AppLayout` 改为响应式：
  - **桌面**：保留左侧侧边栏。
  - **小屏**：顶栏（汉堡菜单 + 应用名 + 通知铃 + 主题切换），点击汉堡用 Radix `Dialog`/`Sheet` 滑出抽屉导航；选中后自动关闭。
- 通知铃与主题切换钮在各尺寸均可达。

### 新增 Radix 原语（shadcn 风）
`Tabs`、`Sheet`/`Dialog`（抽屉与弹层）、`DropdownMenu`、`Skeleton`。沿用现有 `components/ui/` 约定与 CVA 模式。

## 三个高频流程重构

### ① 仪表盘 → 决策驾驶舱（`DashboardPage`）
- 顶部 4 个**决策指标**：总投入、名义市值、累计收益（`<Delta>`）、最大回撤（`<Delta>`）。
- 名义价值曲线 sparkline（复用 recharts / 现有 performance 数据）。
- **"需要关注"聚合卡**：未读告警、即将执行的调度、可下载的新报表，均可点击直达。
- 右上角主操作"＋ 发起分析"；保留最新通知/最近告警/最近报表（用新空态/骨架）。
- 数据来源沿用现有 `/api/dashboard/overview`，必要时复用 `/api/portfolios/:id/performance`（不新增接口；若仪表盘需要组合级曲线，用现有接口聚合或仅展示已有字段）。

### ② 组合详情 → 标签化工作台（`PortfolioDetailPage`）
- 把现状分散的 detail / analyze / history / performance / 告警 多页，合并为**一个带 Tab 的工作台**：`概览/持仓` `分析报告` `绩效` `告警` `历史`。
- 顶部固定区：组合名 + 持仓数 + 关键数字（市值/累计/回撤，用 `<Delta>`）+ 主操作"＋ 发起分析"。
- **保留深链兼容**：现有路由（`/portfolios/:id/analyze`、`/history`、`/performance`、`/runs/:runId`）继续可用，映射到对应 Tab（或重定向到带 Tab 状态的工作台），避免书签/外链失效。

### ③ 发起分析 / 快速分析（`PortfolioAnalyzePage` + `QuickAnalyzePage`）
- 持仓录入更清晰（表格式、行内增删）；AI/信息源配置收进可折叠面板/侧栏，减少视觉噪声。
- 运行态：进度指示 + 结果分区；Markdown 报告排版优化（沿用 `react-markdown`，补样式）；信息源结果用可折叠面板。
- 两个入口**共用同一套录入/结果组件**，减少重复。

## 技术方案

- **增量原地重构**，不换框架：继续用 React 19 + Tailwind + Radix + TanStack Query + RHF + recharts。
- 新增依赖仅 `sonner`（toast）。其余用现有 Radix 自建原语。
- 不动 `frontend/src/lib/*-api.ts` 的接口契约（除非纯类型/无副作用整理）。
- **放弃的备选**：引入整套组件库 / 设计系统包 / Storybook —— 对单用户本地工具属过度工程（YAGNI）。

## 测试与验证

- **前端**：现有 vitest + RTL 测试保持通过；为新原语补测试：`ThemeProvider`（三态切换 + 持久化）、`<Delta>`（红涨绿跌上色与格式）、`<EmptyState>`/`<ErrorState>`，以及改版后的 `DashboardPage`/`PortfolioDetailPage` 关键交互。
- 验证命令：`npm run lint`、`npm run test`、`npm run build` 全绿。
- 视觉/响应式：浅色与深色各核对一遍；窄屏（≤768px）确认抽屉导航与顶栏可用。
- **后端**：本轮不动后端代码；`go test ./...` 不受影响（作为回归确认）。

## 交付建议（供 writing-plans 拆分参考）

1. **基础层**：CSS token 落地 + `.dark` 配色 + 语义色 token + `ThemeProvider` + 新 Radix 原语（Tabs/Sheet/DropdownMenu/Skeleton）+ `sonner` 接入。
2. **状态原语 + 全局**：`<Skeleton>`/`<EmptyState>`/`<ErrorState>`/`<PageHeader>`/`<Delta>`；响应式 `AppLayout`（手机导航 + 主题切换）；全站替换裸状态与硬编码色（共享组件优先）。
3. **三个高频流程**：仪表盘驾驶舱 → 组合标签化工作台（含深链兼容）→ 发起/快速分析。
4. **轻度抛光收尾**：其余页面套用新组件/配色，深浅色与窄屏巡检，补测试。

## 风险与注意

- **深链兼容**：组合工作台合并多页时，旧路由必须仍可访问（重定向或 Tab 路由），否则书签/历史链接失效。
- **token 化范围**：避免一次性全量改色导致回归面过大；按"共享原语 + 高频页面优先，其余继承"控制风险。
- **深色对比度**：`.dark` 下红涨绿跌与文字需保证可读对比度（避免暗背景上低饱和绿不可见）。
