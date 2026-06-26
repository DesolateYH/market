# 设计：AI 配置按用户化 + 管理员管理 + 只读模型徽章

日期：2026-06-27

## 背景与目标

当前 `app_setting` 是全局单租户存储，`/settings` 页面在所有登录用户的导航里，且任何登录用户都能读写设置（仅 `/accounts` 账号管理是管理员专属）。多用户登录与按用户数据隔离（Plan 1 + Plan 2）已落地，但设置仍是全局共享的中间态。

本设计实现：

1. **设置界面对普通用户不可见**：`/settings` 整页改为仅管理员可见、可编辑。
2. **AI 配置按用户**：每个用户有独立的 AI 配置（provider / model / key / ACP），由管理员在账号管理界面逐个配置。
3. **普通用户可见当前模型**：在侧边栏底部显示只读徽章（如"模型：Opus 4.8"），展示该用户当前生效的模型；无密钥可见。

### 范围

- **按用户**：仅 AI 配置（`provider` / `base_url` / `api_key` / `model_name` / `acp_config`）。
- **保持全局（仅管理员）**：SMTP、OCR、数据源（`source_config`）配置。
- 普通用户**不编辑任何设置**；管理员（含管理员自己）的 AI 配置也通过账号管理界面逐人设置。

## A. 数据模型与迁移

### 新表 `user_ai_config`

```sql
CREATE TABLE user_ai_config (
    user_id    TEXT PRIMARY KEY,
    value_json TEXT NOT NULL,
    updated_at INTEGER NOT NULL,
    FOREIGN KEY (user_id) REFERENCES user(id) ON DELETE CASCADE
);
```

### 迁移 011

- 建表 `user_ai_config`。
- 若 `app_setting` 存在 `ai_config` 行，把其 JSON **复制给每个现有 `user`**（保证现有用户行为不变）。
- 复制完成后**删除** `app_setting` 中的 `ai_config` 行（避免遗留歧义）。
- `app_setting` 其余内容（`source_config` / `smtp_config` / `ocr_config`）保持原样，继续作为全局设置。

> 选型说明：相较"把 `app_setting` 改复合主键 (user_id, key)"（原 Plan 2.5 设想），新建独立表改动面更小、风险更低——全局设置的 `SettingsRepository` 完全不变。

## B. 后端服务与 userID 串接

### 仓储

- 新 `UserAIConfigRepository`：
  - `Get(ctx, userID) (json.RawMessage, bool, error)`
  - `Set(ctx, userID, value json.RawMessage) error`（upsert）
  - 删除随用户 FK 级联，无需显式接口。

### SettingsService 拆分

- AI 相关方法改为按用户：
  - `GetAIConfig(ctx, userID) (domain.AIConfig, error)`（无行 → 代码默认 `defaultAIConfig()`）
  - `UpdateAIConfig(ctx, userID, patch AIConfigUpdate) error`
  - 掩码读侧视图 `AIConfigView(ctx, userID) (AIConfigView, error)`
- SMTP / OCR / source 方法签名与行为不变（全局）。
- 全局 `View()`（供 `/settings`）去掉 AI 部分，只返回 `source_config` / `smtp_config` / `ocr_config`。

### domain 助手 `AIConfig.ModelLabel()`

推导人类可读的模型短名，供徽章与只读展示：

- `openai_compatible` → `model_name`；空 → "未配置"
- ACP + `claude_code` → 按固定 enum 映射（`default`→"Opus 4.8"、`sonnet`→"Sonnet 4.6"、`haiku`→"Haiku 4.5"）；空 → "Opus 4.8（默认）"
- ACP + `codex` → `model` 或 "Codex"
- ACP + `custom` → "自定义 ACP"
- 配置不可用（如 openai 无 key）→ 调用方据 `Validate()` 决定是否显示"未配置"

### 消费方 userID 串接（核心改造）

把 `ConfigSource.GetAIConfig(ctx)` 改为 `GetAIConfig(ctx, userID)`，更新所有 AI 配置消费方，从各自已有的用户作用域取 userID：

- `analysis_orchestrator`（分析命令的 owner）
- `recommendation_service`（组合 owner）
- `portfolio_import_service`（当前请求用户）
- `alert_service`（告警的 owner 用户）
- quick-analyze handler（`bindAnalyzeCommand`，请求上下文用户）
- task handler（quick-analysis 密钥合并）

这些路径在 Plan 2 已按用户作用域，userID 均可取到。SMTP / OCR / source 消费方（`smtp.go`、`report_mailer.go`、orchestrator 的 `GetSourceConfig`）**不改**，仍取全局。

## C. API 与鉴权

### 改动

- `GET/PUT /api/settings` → **增加 `RequireAdmin`**；载荷只剩全局设置（去掉 AI 字段）。
- `POST /api/settings/acp/probe` → **增加 `RequireAdmin`**（供管理员的 AI 配置抽屉使用）。

### 新增（管理员，`/api/accounts/:id` 下，`RequireAdmin`）

- `GET /api/accounts/:id/ai-config` → 目标用户的掩码 `AIConfigView`。
- `PUT /api/accounts/:id/ai-config` → 对目标用户应用 `AIConfigUpdate`。

### 新增（任意登录用户）

- `GET /api/me/ai-model` → `{ "provider": string, "model_label": string }`。不含任何密钥，供侧边栏徽章。

## D. 前端

- 抽取 `<AIConfigForm>`：把现有 `SettingsPage` 的 AI 配置区（provider 切换、openai 字段、ACP 字段、probe、model/thought 下拉）抽成可复用组件，接收 load/save 回调。
- `SettingsPage`：只保留全局设置（SMTP/OCR/source）；路由与导航改为**仅管理员可见**（条件与 `/accounts` 一致）；标签改为"全局设置"。
- `AccountsPage`：每行加"配置"按钮 → 打开抽屉（`Sheet`/`Dialog`），内嵌 `<AIConfigForm>`，数据走 `GET/PUT /api/accounts/:id/ai-config`，probe 走管理员 probe 接口。
- 新 `<ModelBadge>`：放侧边栏底部，调 `GET /api/me/ai-model`，显示"模型：{model_label}"；所有用户可见。

## E. 边界情况

- **新用户无 AI 配置行**：`GetAIConfig` 返回代码默认；徽章显示 `ModelLabel()`，若不可用显示"未配置"；分析时按现有 `Validate()` 报错，前端提示"请联系管理员配置"。
- **删除用户**：`user_ai_config` 随 FK 级联清除。
- **管理员配置自己**：在账号页自己那一行操作；`/settings` 不再含 AI。

## F. 测试

- `UserAIConfigRepository` 仓储测试：get/set、用户间隔离。
- 迁移 011 测试：建表 + 现有全局 `ai_config` 复制给每个用户 + 删除全局行。
- `SettingsService` 按用户 AI 测试：无行取默认、patch 保密规则（空 key 不覆盖）。
- `AIConfig.ModelLabel()` 多 provider 单测。
- handler 测试：`/accounts/:id/ai-config` 需管理员且按目标用户作用域；`/me/ai-model` 普通用户可取；`/settings` 与 `/settings/acp/probe` 对普通用户返回 403。
- 前端：AccountsPage 抽屉读写、ModelBadge 渲染、SettingsPage 仅管理员（普通用户导航无入口/路由守卫）。

## 非目标

- 不把 SMTP/OCR/source 改为按用户。
- 不改 `app_setting` 为复合主键。
- 不引入设置的版本/审计历史。
