# AI 基金智能分析系统

自托管的投资组合分析工作台。前端录入持仓和 AI 配置，后端聚合行情与资讯数据，并通过 OpenAI-compatible Chat Completion API 或 ACP 本地 agent 生成 Markdown 分析报告。支持多账号（管理员 / 普通用户），数据按账号隔离。

## 功能

- 支持基金代码、A 股后缀代码和 Yahoo Finance 代码的行情查询。
- 支持 OpenAI-compatible API Base URL、API Key、模型名、TuShare Token 配置。
- 支持 ACP provider，通过本地 Codex CLI、Claude Code CLI 或自定义 ACP agent 生成分析报告。
- 支持配置 AI 分析信息源：行情源、网页 URL、RSS、OpenAI Web Search。
- 分析结果返回本次使用的信息源、抓取状态、摘要和失败原因。
- 应用配置存储在后端本地 SQLite，密钥读取时脱敏。
- 后端按领域、应用、基础设施、HTTP 接口分层，带输入校验、限流、CORS、请求大小限制和 graceful shutdown。
- 前后端均有基础自动化验证。

## 本地启动

```bash
./start.sh
```

启动后访问：

- Frontend: http://localhost:5173
- Backend health: http://localhost:8000/api/health

首次启动如果没有 `frontend/node_modules`，脚本会自动执行 `npm ci`。

## 手动运行

```bash
cd backend
go test ./...
go run main.go
```

```bash
cd frontend
npm ci
npm run test
npm run lint
npm run build
npm run dev
```

## 配置

后端环境变量：

- `PORT`：后端端口，默认 `8000`
- `ALLOWED_ORIGINS`：CORS 白名单，默认 `http://localhost:5173,http://127.0.0.1:5173`
- `ADMIN_USERNAME` / `ADMIN_PASSWORD`：首次启动创建管理员账号（仅当用户表为空时生效）。`ADMIN_PASSWORD` 留空则随机生成并在日志打印一次，请尽快登录后修改。

前端环境变量：

- `VITE_API_BASE_URL`：API 前缀，默认 `/api`，开发模式由 Vite proxy 转发到后端。

AI API Key、TuShare Token 和信息源配置按当前单用户方案保存在后端本地 SQLite 中。不要在共享设备或不可信机器环境保存密钥。

AI Provider 配置：

- `openai_compatible`：默认模式，使用 OpenAI-compatible Chat Completion API，需要配置 API Base URL、API Key 和 Model Name。
- `acp`：通过 Agent Client Protocol 启动本地 agent 进程，后端通过 stdio 与 agent 通信。

ACP 预设：

- Codex CLI：后端会启动 `npx -y @zed-industries/codex-acp@0.16.0`
- Claude Code CLI：后端会启动 `npx -y @zed-industries/claude-code-acp@0.16.2`
- Custom：填写自定义 command 和逐行 args

ACP 依赖本机已具备对应 agent 的认证状态。生产使用时不要开启会修改文件的自动授权；当前分析报告场景只需要模型输出 Markdown，不需要文件写入能力。

信息源配置说明：

- 行情源默认启用，会按资产代码使用 EastMoney、Yahoo Finance 或 TuShare。
- 网页 URL/RSS 由后端抓取，并限制协议、超时、重定向和内网地址访问。
- OpenAI Web Search 只在 API Base URL 为官方 OpenAI API 时启用；其他 OpenAI-compatible 服务会跳过该来源并返回 warning。

OCR 截图导入：

- 截图导入使用腾讯云 OCR。需要在「设置」页填写 Secret ID、Secret Key 和 Region（默认 `ap-guangzhou`）。
- OCR 密钥与 AI Key 一样保存在后端 SQLite 中，读取时脱敏。
- 上传图片只在请求内处理，不保存原图；截图中的昨日收益和持有收益只用于导入确认，不写入组合持仓。

## 持久化 (Phase 0)

后端使用本地 SQLite 数据库（默认 `./backend/data/app.db`，可通过 `DB_PATH` 环境变量覆盖）。所有应用配置（AI Key、TuShare Token、信息源配置）通过 `/api/settings` 端点存储到该数据库；前端不再使用 `localStorage` 保存密钥。

数据库文件包含明文凭据。请妥善设置文件权限，不要将 `data/` 提交到 git（已加入 `.gitignore`）。

## 组合与历史 (Phase 1)

- 支持创建多个命名「组合」（portfolio），每个组合包含若干持仓。
- 支持在新建/编辑组合时上传持仓截图，生成可确认的持仓草稿；确认后可覆盖或追加到当前组合。
- 组合概览按最新行情估算每笔持仓和整体的当日盈亏（只在行情确实属于当天时才算：基金用盘中估值，或当日已更新的净值；否则显示「—」而不是拿上一交易日的涨幅冒充今天），并给出集中度（最大持仓、前三大合计、有效持仓数），单一持仓过重时标注提示。
- 「再平衡测算」按目标权重（等权预设或手填，可选纳入现金）算出每个标的该买卖多少，纯本地计算、不落库。
- 导出：JSON（可直接回灌 `PUT /api/portfolios/:id`）与 CSV（代码/名称/金额/成本/持有收益/权重，带 UTF-8 BOM 便于 Excel 直接打开）。
- 导入：把改好的 CSV 传回表单即可替换持仓，认自家导出的表头，也认只有 `code,amount` 两列的表格；格式不对时报出具体行号且不动已填内容。
- 持仓表在录了成本的组合里显示每笔的持有收益与收益率，金额/收益列可排序，能直接看出谁在拖后腿。
- 每行有「设置告警」快捷入口，跳转到已预填组合、代码与规则名的新建告警表单。
- 持仓 8 条以上时表格上方出现筛选框（按代码或名称）；合计行始终按整个组合计算，不随筛选变化。
- 录入时填了「金额」和「持有收益」，成本框下方会给出推算值（成本 = 金额 − 持有收益），点一下填入；已填过成本则不打扰。
- 「再平衡测算」的目标权重按组合记在浏览器本地，下次打开还在。
- 组合列表可勾选 2 个以上组合做并排对比（总资产、持仓数、现金占比、最大持仓、当日涨跌）并列出共同持仓。
- 「快速分析」可从任一组合一键载入持仓，用来试算「把 A 换成 B」，不必重录。
- 支持「观察名单」（watchlist）跟踪不持有但关注的标的，可给每条加备注、一键加入组合或发起快速分析。
- 对组合执行分析会自动存档为一次「分析运行」（analysis run），记录输入、报告、数据源与警告，可在历史中回看。
- 新增接口：`/api/portfolios`、`/api/portfolios/:id/analyze`、`/api/portfolios/:id/runs`、`/api/analysis-runs`（快速分析历史）、`/api/analysis-runs/:id`、`/api/watchlists`。
- 原有的无状态 `POST /api/portfolio/analyze` 接口保留不变。

## 定时调度 (Phase 2)

- 支持为组合创建「定时分析」任务：用 cron 表达式（如每日 16:00 `0 16 * * *`）让后端自动触发分析。
- 调度由后端进程内的 cron 调度器驱动（`robfig/cron`）。后端启动时自动加载所有已启用的任务；关闭时停止调度。
- 每次执行记录一条 `job_run`；分析类任务会产生一条 `triggered_by=scheduled` 的 `analysis_run`，可在组合历史中回看。
- 支持「立即执行一次」：不等 cron 触发就跑一遍（停用的任务也能试跑），结果照常写入运行记录。
- 新增接口：`/api/schedules`（CRUD）、`/api/schedules/:id/enable`、`/api/schedules/:id/disable`、`/api/schedules/:id/run`、`/api/schedules/:id/runs`。
- 目标被删除后（比如组合被删），任务会在下次执行时**自动停用**并发一条站内通知说明原因，而不是每次触发都失败一次。
- 注意：调度依赖后端进程常驻；进程未运行期间的任务不会补跑（单用户本地工具的固有限制）。

## 告警与通知 (Phase 3)

- 支持为组合创建价格告警规则，三种指标：持仓价格阈值（`holding_price_abs`）、持仓涨跌幅（`holding_price_pct`）、组合加权涨跌幅（`portfolio_price_pct`）。
- 告警在两个时机评估：每次分析完成后（钩子），以及独立的 `evaluate_alerts` 定时任务（拉取实时行情、不调用 AI）。
- 触发后写入告警事件、生成站内通知；若配置了 SMTP 并在规则中勾选「邮件」渠道，则同时发送邮件。冷却时间内不重复触发。
- 通知中心：侧边栏铃铛显示未读数，`/notifications` 支持标记已读/全部已读/删除。
- 新增接口：`/api/alerts`（CRUD + `/test` 试跑）、`/api/alert-events`、`/api/notifications`（列表/未读数/已读/删除）。SMTP 配置在「设置」页填写，密钥仅存后端、读取时脱敏。
- 通知列表支持「全部已读」和「清空已读」（未读的保留），以及按页加载更早的记录。
- 说明：本期未实现浏览器桌面推送（Web Push），留待后续；组合回撤类告警将在 Phase 4（绩效）随价值序列引擎一起提供。

## 绩效与仪表盘 (Phase 4)

- 首页改为「仪表盘」：组合数/总投入、近 7 天分析次数、未读通知、活跃告警，以及最新通知/最近告警/即将执行的调度三栏。原「快速分析」移至 `/quick-analyze`。
- 组合详情新增「绩效」页：名义价值曲线、累计收益率、最大回撤三张图 + 区间切换（7/30/90 天/全部）。
- 绩效采用「按首次分析价格买入并持有」的**名义模型**（本应用记录的是投入金额成本 + 各时点行情价，不含份额/真实市值），UI 已注明，仅供趋势参考。
- 新增告警指标 `portfolio_drawdown_pct`（组合最大回撤），兑现 Phase 3 的承诺。
- 新增接口：`GET /api/portfolios/:id/performance?range=`、`GET /api/dashboard/overview`。

## 调仓建议

- 支持为组合配置可用现金和风险档位（保守 / 平衡 / 进取）。
- 系统可手动或定时生成基金/ETF 调仓建议，输出目标仓位、买入、卖出、持有和观察项。
- AI 只生成目标仓位和理由；后端按现金、最小交易金额、单标的上限和单日最大调仓比例计算可执行金额。
- 可把建议复制成买入/卖出交易清单，粘贴到券商 App 下单；「标记已执行」需二次确认，确认后按金额近似更新本地组合和现金。
- 可与上一份建议对比，只看动作发生变化的标的。
- 不接券商真实下单，不做份额级成交、费用或税费模拟；输出仅供研究参考，不构成投资建议。

## 报表系统 (Phase 5)

- 支持「报表模板」：选择组合（可多选）、区块（持仓概览 / AI 分析摘要 / 绩效指标 / 近期告警）、输出格式（Markdown / HTML / Excel XLSX）、邮件收件人。
- 「立即生成」即时出报表，或新建 `generate_report` 定时任务（调度页选「生成报表」+ 模板）周期性生成；配了收件人则把文件作为邮件附件发出。
- 生成记录可在 `/report-runs` 查看并下载；仪表盘新增「最近报表」卡。
- 文件存于 `./data/reports/{模板}/{运行}.{ext}`（可用 `REPORTS_DIR` 覆盖）。
- 新增接口：`/api/report-templates`（CRUD + `/render`）、`/api/report-runs`（列表 + `/:id/download`）。
- 模板里被删除的组合会被跳过并在报表里注明「N 个组合已不存在」；如果一个都不剩，这次渲染直接失败（而不是产出一份只有标题的空报表），对应的调度会自动停用。
- 说明：PDF 暂未实现（HTML 报表可用浏览器「打印为 PDF」）；调度依赖后端常驻进程。

## 界面现代化 (Phase 6)

- 统一「克制专业」视觉语言：全站走 CSS 设计 token；新增**深色模式**（跟随系统 + 顶栏手动切换，选择持久化）。
- **手机/平板导航**：小屏顶栏 + 抽屉菜单（桌面端仍为侧边栏）。
- 现代状态反馈：骨架屏（加载）、空状态、错误态（带重试）、操作 toast（`sonner`）。
- 金融语义色统一为**红涨绿跌**（`<Delta>` 组件 + `--up`/`--down` token）。
- 三个高频流程重构：仪表盘（决策驾驶舱）、组合详情（标签化工作台，旧 URL 自动重定向到对应标签）、发起/快速分析（信息源可折叠、报告排版优化）。
- **⌘K / Ctrl+K 命令面板**：跳转到任意页面或组合，支持中文名与拼音/英文关键词、方向键与回车。
- 浏览器标签页标题跟随当前页；打不开的地址显示「页面不存在」并保留侧边栏，而不是全屏报错。
- 宽表格在窄屏内部横向滚动（不再撑破整页），金额与百分比列右对齐并用等宽数字对齐位数。
- 告警事件与通知列表按页加载，页满时给「加载更多」，切换筛选不会残留上一次的结果。
- 纯前端改造，无后端/接口变更。

## 运行时与存储

- 只增不减的表有保留窗口，后端每 12 小时清一次（启动时先跑一次）：行情缓存 30 天、过期会话立即、登录审计 365 天。日志会打印清理条数。
- 异步任务队列有上限（默认 256 排队 / 2 worker）；队列满时入队接口返回 503「排队的任务太多，请稍后再试」，不会挂住请求。任务中心只保留最近 200 条记录（完成的按时间淘汰），历史结果本身存在 `analysis_run` 里。
- 批量行情单次请求最多 60 个代码、6 并发、整体 20 秒预算；超时的代码会出现在响应的 `failed` 里，前端据此退化为「无当日涨跌」。
- 报表文件不会自动过期：在「报表运行」里逐条删除，会连服务器上的文件一起删（只删 `REPORTS_DIR` 内的路径）。

## 备份与恢复

- `GET /api/backup` 把当前账号的组合、观察名单、告警规则打包成一个带版本号的 JSON 文件下载（组合页「导出备份」）。
- `POST /api/backup/restore` 从该文件重建内容：**只新增，不覆盖也不删除**，所以往非空账号里恢复会产生重复而不会丢数据。告警规则会重新挂到本次新建的组合上；备份里找不到所属组合的规则会被跳过并在结果里列出。

## 多账号与访问审计

- 口令登录：口令用 bcrypt 存储，会话写在服务端会话表（有效期 30 天，活跃时滑动续期），token 只在客户端保存原文。
- 管理员可在「账号管理」增删改账号（管理员 / 普通用户两种角色），并为单个账号覆盖 AI 配置；「访问记录」可查看登录成功、失败与登出事件。
- 组合、观察名单、告警、调度、报表等数据全部按账号隔离；资讯与资讯解读是全局共享的。
- 接口：`/api/auth/login|logout|me|change-passphrase`、`/api/accounts`（admin）、`/api/accounts/:id/ai-config`（admin）、`/api/login-events`（admin）。

## 配置自检

配置错了不用等任务失败才发现，三处都能当场验证（均为管理员接口，失败时原样返回上游报错）：

- AI：账号管理 →「配置」抽屉里的「测试连接」，用该账号已保存的配置发一次极短对话（`POST /api/accounts/:id/ai-config/test`，30 秒超时）。
- 资讯解读 AI：设置页「资讯解读 AI 配置」卡片的「测试连接」（`POST /api/settings/digest-ai/test`）。
- 邮件：设置页 SMTP 卡片的「发送测试邮件」，走真实通道发一封固定内容的测试邮件（`POST /api/settings/smtp/test`）。

## 财经资讯与 AI 解读

- 后端每 20 分钟抓取东方财富、新浪财经、华尔街见闻的多个频道，按 URL 哈希去重后入库，只保留最近 7 天；单个源失败只记 warning，不影响其他源。
- `/news` 页支持按来源、分类筛选；关键词由后端在整库检索（标题 + 摘要，参数化 LIKE，通配符已转义），不再只搜当前页。
- 「资讯解读」每天 08:30 / 12:30 / 15:30（Asia/Shanghai）用全局解读 AI 汇总窗口内文章，产出主线摘要与行业影响（利好 / 利空 / 中性）及例证标题；管理员可在页面上点「生成解读」立刻触发一次。解读生成后给所有账号发一条站内通知。
- 「与我持仓相关」：按持仓中文名（≥2 字）在最近一周的缓存资讯里筛出提到自己标的的条目；资讯页有范围切换，仪表盘也会显示前 5 条。
- 接口：`/api/news`、`/api/news/relevant`、`/api/news/sources`、`/api/news/refresh`（admin）、`/api/news/digest`、`/api/news/digests`、`/api/news/digest/refresh`（admin）。

## 基金发现

- 选定一个行业，AI 从真实候选池里挑选基金，给出近 1/3/6/12 月收益、基金经理、同类排名、规模、推荐理由与风险提示。
- 每条推荐可一键加入观察名单，或跳到快速分析进一步看；历史推荐可回看，失败的运行会显示失败原因并可重试。
- 接口：`/api/industries`、`/api/industry-recommendations/async`、`/api/industry-recommendation-runs`。

## 任务中心

- 组合分析、调仓建议、基金发现等耗时操作走异步任务：入队后立即返回，任务中心通过 SSE 推送阶段进度，可取消、重试、清理已完成。
- 接口：`/api/tasks`、`/api/tasks/stream`（SSE）、`/api/tasks/:id/cancel`、`/api/tasks/:id/retry`、`/api/tasks/clear-finished`。

## AI 输出的定位

所有 AI 生成内容（分析报告、资讯解读、基金推荐、导出的报表文件与报表邮件）都带一行说明：由 AI 依据公开行情与资讯生成，仅供参考，不构成投资建议，数据可能延迟或有误。

## 风险提示

本项目输出内容仅供研究参考，不构成投资建议。行情数据可能延迟、不完整或来自第三方接口异常响应；任何交易决策需自行判断风险。
