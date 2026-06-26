# 口令登录改造设计

## 背景与目标

当前登录使用"用户名 + 密码"（`app_user` 表存 username + bcrypt 密码 + role，业务数据按 `user_id` 归属，token 会话 30 天滑动续期）。

本次改造目标：

- 去掉用户名，**口令本身就是凭据**——一个口令 = 一个账号。
- 系统有两种角色（`admin` / `user`），同一角色可有多个账号。
- 保留现有 admin 账号及其名下数据，将其口令设为 `admin12345`。
- admin 登录后可全量管理账号（创建 user/admin、删除、改名、重置口令）。
- 任何已登录账号（含 user）可自助修改自己的口令。
- 数据仍按账号隔离，保留现有 `user_id` 归属机制。

非目标（YAGNI）：自助注册、找回口令、多因素、口令复杂度策略（只保留最短长度）。

## 选型

核心难点：没有用户名，仅凭口令如何定位账号。bcrypt 哈希带盐无法用哈希查表。

- **方案 A（采用）**：登录时取出所有账号，逐个 `bcrypt.CompareHashAndPassword` 比对。账号数量极少，O(n) 可忽略，沿用 bcrypt 安全性最佳，对现有 schema 改动最小。
- 方案 B（否决）：口令存确定性 SHA-256 以便查表。口令低熵（如 `admin12345`），裸 SHA-256 不抗暴力，无必要为微小性能牺牲安全。

## 数据模型

复用现有 `app_user` 与 `session` 表，最小改造 `app_user`：

| 字段 | 变化 |
| --- | --- |
| `username`（UNIQUE） | **删除** |
| `name` | **新增**，显示名/备注，必填，非空 |
| `password_hash` | 语义改为"口令哈希"，仍为 bcrypt |
| `id` / `role` / `created_at` / `updated_at` | 保留 |

业务表的 `user_id` 归属保持不变。

**口令全局唯一约束**：因登录靠口令定位账号，两账号不得共用同一口令。bcrypt 加盐无法用 DB 唯一索引强制，故在应用层强制——创建账号 / 重置口令 / 改口令时，遍历现有账号 `bcrypt.Compare`，命中则拒绝（"口令已被占用"）。

### 迁移（migration 010）+ 启动引导

1. SQL 迁移：`app_user` 增加 `name` 列（先可空），删除 `username` 列及其唯一索引。
2. 启动引导（Go，在 migrate 之后执行，替换现有 `EnsureAdmin` 逻辑）：
   - 若库中存在遗留 admin 账号（固定 ID `00000000-0000-0000-0000-000000000001`）：
     - `name` 为空则补 `"管理员"`；
     - 通过一次性标记（写入 `app_setting` 的 `passphrase_migrated` 标志）将其口令设为 `bcrypt("admin12345")`，仅执行一次，避免每次启动覆盖 admin 后续改过的口令；其名下数据原样保留。
   - 若库中没有任何账号：新建一个管理员账号 `name="管理员"`、`role=admin`、口令 `admin12345`。

## 后端接口

### 认证

- `POST /api/auth/login` — 入参 `{ "passphrase": "..." }`；遍历账号 bcrypt 比对，命中则签发 token；返回 `{ account: { id, name, role }, token }`。
- `GET /api/auth/me` — 返回当前账号 `{ id, name, role }`。
- `POST /api/auth/logout` — 删除当前会话（不变）。
- `POST /api/auth/change-passphrase` — 任何已登录账号；入参 `{ old_passphrase, new_passphrase }`；校验旧口令 → 全局唯一校验新口令 → 更新。
- **移除** `POST /api/auth/register`（不再自助注册）。

会话机制完全不变：随机 token → SHA-256 存 `session` 表 → 30 天滑动续期 → 前端 localStorage。

### 账号管理（`RequireAuth` + `RequireAdmin`）

- `GET /api/accounts` — 列表，返回 `id / name / role / created_at`，**绝不返回口令哈希**。
- `POST /api/accounts` — 创建，入参 `{ name, role, passphrase }`，`role` 可为 `user` 或 `admin`。
- `PATCH /api/accounts/:id` — 入参 `{ name?, role?, passphrase? }`，支持改名 / 改角色 / 重置口令（任一可选）。
- `DELETE /api/accounts/:id` — 删除账号并**级联删除其名下所有数据**（按 `user_id` 清理各业务表后删账号）。

**护栏**：

- 删除 / 降级最后一个 admin 账号时拒绝（防锁死）。
- 创建 / 改口令 / 改口令时新口令撞已有账号 → 返回"口令已被占用"。

## 前端

- `LoginPage`：由"用户名 + 密码"两个输入框 → 改为**单个口令输入框**（password 类型）。
- auth context：`username` 字段 → `name`；其余（token 存取、401 拦截跳登录）不变。
- **账号管理页**（仅 `role === 'admin'` 可见入口）：账号列表 + 新建（name/role/passphrase）+ 编辑（改名/角色/重置口令）+ 删除（二次确认）。
- **修改口令入口**：登录后在用户菜单/设置中，所有角色可见，调用 `change-passphrase`。

## 校验与错误处理

- 口令规则：最短 6 位（`admin12345` 满足），其余不限。
- 登录失败统一返回"口令错误"，不泄露账号是否存在。
- `name` 必填非空。
- 删除最后一个 admin / 降级最后一个 admin → 明确错误提示。

## 测试

- 后端：
  - 登录——正确口令命中对应账号与角色；错误口令统一报错；多账号下精确命中。
  - 口令唯一——创建/改口令撞口令被拒。
  - 账号 CRUD——创建 user/admin、改名/角色/重置口令、删除级联清数据。
  - 护栏——删/降最后一个 admin 被拒。
  - 启动引导——遗留 admin 口令置为 admin12345 且仅一次；空库 seed 管理员。
  - change-passphrase——旧口令错误被拒、新口令唯一校验。
- 前端：
  - 登录页单口令框提交流程。
  - 账号管理页 admin 可见、user 不可见；CRUD 交互。
  - 修改口令交互。

## 影响文件（预估）

- 后端：`domain/user.go`、`application/auth_service.go`、`interfaces/http/handlers_auth.go`、`interfaces/http/middleware_auth.go`、`interfaces/http/router.go`、`infrastructure/repository/user_repo.go`、新增账号管理 handler/service、`db/migrations/010_*.sql`、`main.go`（引导逻辑）。
- 前端：`pages/LoginPage.tsx`、`components/auth-provider.tsx`、`components/auth-context.ts`、`lib/auth-api.ts`、新增账号管理页与修改口令组件、`router.tsx`。
