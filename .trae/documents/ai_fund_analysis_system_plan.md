# AI 基金智能分析系统实施计划

## 1. 概述 (Summary)
本项目旨在从零开始构建一个“AI 基金智能分析系统”。用户可以输入自己持有的基金代码和金额，系统将聚合多方数据源（天天基金/东方财富、TuShare、Yahoo Finance）获取最新的基金/资产数据，并允许用户自定义配置 AI API（如输入自定义的 Base URL 和 API Key 接入兼容 OpenAI 格式的大模型），由 AI 综合数据给出当前持仓分析、调仓建议及未来发展趋势。

## 2. 当前状态分析 (Current State Analysis)
- **当前状态**：空项目（全新目录 `c:\Users\DesolateYH\GolandProjects\market`）。
- **技术栈**：
  - 后端：Python 3 + FastAPI
  - 前端：React + Vite + TailwindCSS + shadcn/ui
  - 数据源：天天基金（爬虫/公开API）、TuShare（需用户提供Token）、Yahoo Finance（通过 `yfinance` 库）。
  - AI 接入：支持 OpenAI 兼容接口，允许用户前端配置 `API Key`、`Base URL` 和 `Model Name`。

## 3. 提议的更改与架构 (Proposed Architecture & Changes)

### 3.1 目录结构规划
创建前后端分离的项目结构：
```text
market/
├── backend/            # Python FastAPI 后端
│   ├── app/
│   │   ├── api/        # 路由层 (endpoints)
│   │   ├── core/       # 配置与核心逻辑
│   │   ├── models/     # Pydantic 数据模型
│   │   ├── services/   # 业务逻辑 (数据获取、AI分析)
│   │   └── main.py     # FastAPI 入口
│   └── requirements.txt
└── frontend/           # React 前端 (Vite)
    ├── src/
    │   ├── components/ # UI 组件 (表单、图表、设置面板)
    │   ├── pages/      # 页面视图
    │   ├── services/   # 后端 API 交互层
    │   ├── store/      # 状态管理 (存储用户配置)
    │   └── App.tsx
    └── package.json
```

### 3.2 核心模块实现详情

**后端 (Backend)**
- `backend/app/services/data_fetcher.py`: 
  - 实现数据源策略模式。
  - `EastMoneyFetcher`: 抓取天天基金/东方财富网的公募基金净值、历史收益。
  - `TuShareFetcher`: 调用 TuShare SDK 获取 A 股/基金宏观数据（需配置 Token）。
  - `YahooFetcher`: 使用 `yfinance` 获取海外 ETF 或美股数据。
- `backend/app/services/ai_analyzer.py`:
  - 接收用户配置的 API 参数 (Base URL, API Key, Model)。
  - 组装 Prompt：将获取到的基金基本面数据、历史净值、用户持仓金额作为上下文，要求 AI 生成风险评估、调仓建议和趋势预测。
- `backend/app/api/endpoints.py`:
  - `POST /api/analyze`: 接收持仓清单和 AI 配置，拉取数据并返回 AI 分析报告。
  - `GET /api/fund/info`: 模糊搜索或精确查询单个基金的基本信息。

**前端 (Frontend)**
- `frontend/src/components/SettingsPanel.tsx`: 
  - 允许用户输入并本地保存（LocalStorage）AI 接口配置（如 Base URL、API Key）以及 TuShare Token。
- `frontend/src/components/PortfolioInput.tsx`:
  - 提供动态表单，让用户添加基金代码（支持 A股/公募/美股代码）及持有金额。
- `frontend/src/components/AnalysisDashboard.tsx`:
  - 展示汇总的持仓饼图、AI 分析结果（Markdown 渲染）、具体的调仓建议。

## 4. 假设与决策 (Assumptions & Decisions)
- **AI 接口兼容性**：假设用户使用的 AI 服务（如 DeepSeek、通义千问等）均提供兼容 OpenAI 格式的 API，后端统一使用 OpenAI Python SDK 并替换 `base_url` 来实现调用。
- **数据源识别**：系统将通过基金代码的后缀或规则自动路由到合适的数据源（例如：6位纯数字默认走天天基金，带 `.SS`/`.SZ` 走 TuShare，其他英文代码走 Yahoo Finance）。
- **持久化**：第一版为纯工具形态，用户的持仓和 API 密钥保存在浏览器 `localStorage` 中，后端无状态，不引入数据库，以保证轻量和隐私安全。

## 5. 验证步骤 (Verification Steps)
1. **环境初始化**：分别运行前端 `npm run dev` 和后端 `uvicorn app.main:app`，确保服务正常启动。
2. **配置测试**：在前端设置面板填入一个可用的 AI API Key 和 Base URL。
3. **数据抓取测试**：输入一个常见的基金代码（如易方达蓝筹 005827），验证能否正确拉取基本面数据。
4. **AI 分析测试**：提交分析请求，验证后端能否成功组装 prompt、调用 AI 接口并流式或一次性返回结构化的分析建议。
5. **UI 验证**：确认前端图表正确渲染，AI 建议排版清晰（Markdown 支持）。
