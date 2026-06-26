# 口令登录改造 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把登录从"用户名+密码"改为"纯口令"——口令即凭据即账号身份；admin 可管理账号（增删改、user/admin 两种角色），任意账号可自助改口令。

**Architecture:** 复用现有 `app_user` + `session` 表与 token 会话机制。登录不再按用户名查表，而是取出全部账号逐个 `bcrypt.Compare`（账号数极少，O(n) 可忽略）。`username` 列重建去除，新增 `name` 显示名。新增 `AccountService` + `/api/accounts` 管理接口。前端登录页改单口令框，新增账号管理页与改口令弹窗。

**Tech Stack:** 后端 Go + gin + sqlx + SQLite + bcrypt；前端 React 19 + react-router-dom + axios + Vite + Vitest。

## Global Constraints

- **Go 命令工作目录**：所有 `go` 命令在 `backend/` 目录下执行。`go` 可执行文件为 `/usr/local/bin/go`（已在 PATH）。若 compound 命令里的 `cd` 被拦截，分两步执行：先确认在 `backend/`，再跑 `go ...`。
- **前端 Node 版本**：必须用 node v20.20.0。每个前端命令前先 `export PATH="/Users/ws.qiu/.nvm/versions/node/v20.20.0/bin:$PATH"`，并用 `npm --prefix /Users/ws.qiu/GolandProjects/personal/market/frontend run <script>`（不要用 `cd frontend && ...`，本环境 compound 里的 `cd` 会静默失败）。
- **保留现有 admin 数据**：固定 ID `00000000-0000-0000-0000-000000000001` 的 admin 账号及其名下业务数据必须保留；其口令一次性置为 `admin12345`。
- **口令规则**：6..72 字节（bcrypt 输入上限 72）。`admin12345` 满足。
- **口令全局唯一**：任意两个账号不得拥有同一口令（否则登录无法定位身份）。创建/改口令/重置口令时遍历校验。
- **Go 字段命名**：仅把 `domain.User.Username` 改名为 `Name`；`PasswordHash` 字段名与 `password_hash` 列名保持不变（语义改为"口令哈希"），以减少改动面。
- **角色**：`domain.RoleAdmin` / `domain.RoleUser` 不变。
- **登录失败统一文案**：口令错误一律返回 401 + "口令错误"，不区分账号是否存在。
- **最后一个 admin 护栏**：不得删除、也不得把"最后一个 admin"降级为 user。
- 提交信息结尾附：`Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>`

---

### Task 1: 领域模型 + 数据库迁移

把账号模型从 username 改为 name + passphrase 语义，并重建 `app_user` 表去掉 `username` 列。

**Files:**
- Modify: `backend/internal/domain/user.go`
- Test: `backend/internal/domain/user_test.go`
- Create: `backend/internal/infrastructure/db/migrations/010_passphrase_login.sql`

**Interfaces:**
- Produces:
  - `domain.User` 结构体字段 `Name string`（替换 `Username`），保留 `PasswordHash string`。
  - `domain.ValidateName(raw string) error` → 失败返回 `domain.ErrInvalidName`。
  - `domain.ValidatePassphrase(p string) error` → 失败返回 `domain.ErrInvalidPassphrase`。
  - 新错误：`domain.ErrInvalidName`、`domain.ErrInvalidPassphrase`、`domain.ErrPassphraseTaken`、`domain.ErrLastAdmin`。
  - 保留：`domain.ErrInvalidCredentials`、`domain.ErrUserNotFound`、`domain.ErrSessionExpired`、`domain.ErrSessionNotFound`、`domain.RoleAdmin/RoleUser`、`Role.Normalized()`。
  - 删除：`Username` 字段、`NormalizeUsername`、`ValidateUsername`、`usernamePattern`、`ErrInvalidUsername`、`ErrUsernameTaken`、`ErrInvalidPassword`、`ValidatePassword`。

- [ ] **Step 1: 重写 domain 测试（先红）**

把 `backend/internal/domain/user_test.go` 整文件替换为：

```go
package domain

import (
	"errors"
	"testing"
)

func TestValidateName(t *testing.T) {
	if err := ValidateName("  老王  "); err != nil {
		t.Fatalf("valid name rejected: %v", err)
	}
	if err := ValidateName(""); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName for empty, got %v", err)
	}
	if err := ValidateName("   "); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName for blank, got %v", err)
	}
	long := make([]rune, 65)
	for i := range long {
		long[i] = 'a'
	}
	if err := ValidateName(string(long)); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName for >64 runes, got %v", err)
	}
}

func TestValidatePassphrase(t *testing.T) {
	if err := ValidatePassphrase("admin12345"); err != nil {
		t.Fatalf("valid passphrase rejected: %v", err)
	}
	if err := ValidatePassphrase("12345"); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase for <6, got %v", err)
	}
	long := make([]byte, 73)
	for i := range long {
		long[i] = 'a'
	}
	if err := ValidatePassphrase(string(long)); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase for >72 bytes, got %v", err)
	}
}

func TestRoleNormalized(t *testing.T) {
	if RoleAdmin.Normalized() != RoleAdmin {
		t.Fatal("admin should stay admin")
	}
	if Role("garbage").Normalized() != RoleUser {
		t.Fatal("unknown role should normalize to user")
	}
}
```

- [ ] **Step 2: 跑测试确认编译失败/红**

Run（工作目录 `backend/`）：`go test ./internal/domain/...`
Expected: 编译失败（`ValidateName`/`ValidatePassphrase`/`ErrInvalidName` 等未定义）。

- [ ] **Step 3: 重写 `domain/user.go`**

整文件替换为：

```go
package domain

import (
	"errors"
	"strings"
	"time"
)

type Role string

const (
	RoleAdmin Role = "admin"
	RoleUser  Role = "user"
)

// Normalized 把未知角色归一为普通用户。
func (r Role) Normalized() Role {
	if r == RoleAdmin {
		return RoleAdmin
	}
	return RoleUser
}

type User struct {
	ID           string
	Name         string
	PasswordHash string // 口令的 bcrypt 哈希
	Role         Role
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type Session struct {
	ID         string
	TokenHash  string
	UserID     string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastSeenAt time.Time
}

var (
	ErrInvalidName        = errors.New("invalid name")
	ErrInvalidPassphrase  = errors.New("invalid passphrase")
	ErrPassphraseTaken    = errors.New("passphrase already taken")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrSessionExpired     = errors.New("session expired")
	ErrSessionNotFound    = errors.New("session not found")
	ErrUserNotFound       = errors.New("user not found")
	ErrLastAdmin          = errors.New("cannot remove the last admin")
)

// ValidateName 要求去空白后非空且不超过 64 个字符。
func ValidateName(raw string) error {
	n := strings.TrimSpace(raw)
	if n == "" || len([]rune(n)) > 64 {
		return ErrInvalidName
	}
	return nil
}

// ValidatePassphrase 要求 6..72 字节（72 为 bcrypt 输入上限）。
func ValidatePassphrase(p string) error {
	if len(p) < 6 || len(p) > 72 {
		return ErrInvalidPassphrase
	}
	return nil
}
```

- [ ] **Step 4: 跑测试确认通过**

Run（`backend/`）：`go test ./internal/domain/...`
Expected: PASS。

- [ ] **Step 5: 写迁移文件 `010_passphrase_login.sql`**

注意：`username` 是 `NOT NULL UNIQUE`，SQLite 无法对带 UNIQUE 的列 `DROP COLUMN`，故用本仓库已有的"表重建"模式（见 `007_nullable_run_portfolio.sql`）。重建时 `DROP TABLE app_user` 会经 `session` 的 FK 级联清空会话——改造后需重新登录一次，可接受。

```sql
-- 010_passphrase_login.sql
-- 口令登录改造：去掉 app_user.username（NOT NULL UNIQUE，无法直接 DROP COLUMN），
-- 新增 name 显示名。采用 SQLite 标准表重建（与 007 同模式）。
-- 重建会清空 session（DROP TABLE app_user 时经 FK ON DELETE CASCADE 级联删除），
-- 用户改造后需重新登录一次。迁移在单事务内执行，foreign_keys 行为与 007 一致。
CREATE TABLE app_user_new (
  id            TEXT PRIMARY KEY,
  name          TEXT NOT NULL DEFAULT '',
  password_hash TEXT NOT NULL,
  role          TEXT NOT NULL DEFAULT 'user',
  created_at    INTEGER NOT NULL,
  updated_at    INTEGER NOT NULL
);

INSERT INTO app_user_new (id, name, password_hash, role, created_at, updated_at)
  SELECT id, username, password_hash, role, created_at, updated_at FROM app_user;

DROP TABLE app_user;
ALTER TABLE app_user_new RENAME TO app_user;
```

- [ ] **Step 6: 验证迁移可应用（用内存库迁移冒烟）**

Run（`backend/`）：`go test ./internal/infrastructure/db/...`
Expected: PASS（migrator 测试会对内存库跑全部迁移，含 010；现有 repo 测试此刻可能因引用旧字段而编译失败属正常，将在 Task 2 修复——本步只验证 db 包自身测试）。

- [ ] **Step 7: 提交**

```bash
git add backend/internal/domain/user.go backend/internal/domain/user_test.go backend/internal/infrastructure/db/migrations/010_passphrase_login.sql
git commit -m "feat(auth): passphrase domain model + drop username column

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

### Task 2: 用户仓储层（ListAll / UpdateProfile / Delete）

仓储改用 `name` 列，提供登录遍历所需的 `ListAll`，以及账号管理所需的 `UpdateProfile` 和级联删除 `Delete`。

**Files:**
- Modify: `backend/internal/infrastructure/repository/user_repo.go`
- Modify: `backend/internal/infrastructure/repository/ownership_backfill.go`（仅复用 `ownedTables`，不改逻辑——确认其为包级可见变量，无需改动；若需要在 user_repo.go 引用 `ownedTables`，它们同属 `repository` 包，直接可用）
- Test: `backend/internal/infrastructure/repository/user_repo_test.go`

**Interfaces:**
- Consumes: `domain.User{ID,Name,PasswordHash,Role,...}`（Task 1）。
- Produces（`*repository.UserRepository` 方法）：
  - `Create(ctx, domain.User) error`
  - `GetByID(ctx, id string) (domain.User, bool, error)`
  - `ListAll(ctx) ([]domain.User, error)` — 含 `PasswordHash`，按 `created_at ASC`
  - `UpdatePassword(ctx, id, hash string) error`
  - `UpdateProfile(ctx, id, name string, role domain.Role) error` — 0 行影响返回 `domain.ErrUserNotFound`
  - `Delete(ctx, id string) error` — 事务内删 `ownedTables` 各表 `user_id=?` 行 + `session` `user_id=?` 行 + `app_user` 行；0 行影响返回 `domain.ErrUserNotFound`
  - `CountAll(ctx) (int, error)`
  - 删除：`GetByUsername`

- [ ] **Step 1: 重写 repo 测试（先红）**

把 `backend/internal/infrastructure/repository/user_repo_test.go` 整文件替换为下面内容。测试体直接用 `repo.db.ExecContext` / `repo.db.GetContext` 读写（`UserRepository.db` 为同包可见字段），`newUserRepoForTest` 仍只返回 `*UserRepository`：

```go
package repository

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/db"
)

func newUserRepoForTest(t *testing.T) *UserRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewUserRepository(conn)
}

func TestUserRepository_CreateGetListCount(t *testing.T) {
	repo := newUserRepoForTest(t)
	ctx := context.Background()

	if n, err := repo.CountAll(ctx); err != nil || n != 0 {
		t.Fatalf("CountAll empty = %d, %v", n, err)
	}
	u := domain.User{ID: "u1", Name: "老王", PasswordHash: "h", Role: domain.RoleUser}
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, found, err := repo.GetByID(ctx, "u1")
	if err != nil || !found {
		t.Fatalf("GetByID found=%v err=%v", found, err)
	}
	if got.Name != "老王" || got.Role != domain.RoleUser || got.PasswordHash != "h" {
		t.Fatalf("unexpected user: %+v", got)
	}
	if got.CreatedAt.IsZero() {
		t.Fatal("created_at not set")
	}
	all, err := repo.ListAll(ctx)
	if err != nil || len(all) != 1 || all[0].ID != "u1" || all[0].PasswordHash != "h" {
		t.Fatalf("ListAll = %+v err=%v", all, err)
	}
	if n, _ := repo.CountAll(ctx); n != 1 {
		t.Fatalf("CountAll = %d", n)
	}
}

func TestUserRepository_UpdateProfileAndPassword(t *testing.T) {
	repo := newUserRepoForTest(t)
	ctx := context.Background()
	_ = repo.Create(ctx, domain.User{ID: "u1", Name: "旧名", PasswordHash: "old", Role: domain.RoleUser})
	if err := repo.UpdateProfile(ctx, "u1", "新名", domain.RoleAdmin); err != nil {
		t.Fatalf("UpdateProfile: %v", err)
	}
	got, _, _ := repo.GetByID(ctx, "u1")
	if got.Name != "新名" || got.Role != domain.RoleAdmin {
		t.Fatalf("profile not updated: %+v", got)
	}
	if err := repo.UpdatePassword(ctx, "u1", "new"); err != nil {
		t.Fatalf("UpdatePassword: %v", err)
	}
	got, _, _ = repo.GetByID(ctx, "u1")
	if got.PasswordHash != "new" {
		t.Fatalf("password not updated: %q", got.PasswordHash)
	}
	if err := repo.UpdateProfile(ctx, "missing", "x", domain.RoleUser); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}
}

func TestUserRepository_DeleteCascadesOwnedData(t *testing.T) {
	repo := newUserRepoForTest(t)
	ctx := context.Background()
	_ = repo.Create(ctx, domain.User{ID: "u1", Name: "甲", PasswordHash: "h", Role: domain.RoleUser})
	if _, err := repo.db.ExecContext(ctx,
		`INSERT INTO portfolio (id, name, created_at, updated_at, user_id) VALUES ('p1','组合',0,0,'u1')`); err != nil {
		t.Fatalf("seed portfolio: %v", err)
	}
	if _, err := repo.db.ExecContext(ctx,
		`INSERT INTO session (id, token_hash, user_id, created_at, expires_at, last_seen_at) VALUES ('s1','th','u1',0,0,0)`); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	if err := repo.Delete(ctx, "u1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, found, _ := repo.GetByID(ctx, "u1"); found {
		t.Fatal("user should be gone")
	}
	var pc, sc int
	_ = repo.db.GetContext(ctx, &pc, `SELECT COUNT(*) FROM portfolio WHERE user_id='u1'`)
	_ = repo.db.GetContext(ctx, &sc, `SELECT COUNT(*) FROM session WHERE user_id='u1'`)
	if pc != 0 || sc != 0 {
		t.Fatalf("owned data not purged: portfolio=%d session=%d", pc, sc)
	}
	if err := repo.Delete(ctx, "u1"); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound on second delete, got %v", err)
	}
}
```

> 若 `portfolio` 表的列名与上面 INSERT 不符，先 `go doc` 或查看 `001_init.sql`/`002_portfolios_and_runs.sql` 确认列，调整 seed 语句中的列清单（关键是带上 `user_id='u1'`）。

- [ ] **Step 2: 跑测试确认红**

Run（`backend/`）：`go test ./internal/infrastructure/repository/ -run TestUserRepository`
Expected: 编译失败（`ListAll`/`UpdateProfile`/`Delete` 未定义、`Name` 字段未识别）。

- [ ] **Step 3: 重写 `user_repo.go`**

整文件替换为：

```go
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"market-backend/internal/domain"
)

type UserRepository struct {
	db *sqlx.DB
}

func NewUserRepository(conn *sqlx.DB) *UserRepository {
	return &UserRepository{db: conn}
}

type userRow struct {
	ID           string `db:"id"`
	Name         string `db:"name"`
	PasswordHash string `db:"password_hash"`
	Role         string `db:"role"`
	CreatedAt    int64  `db:"created_at"`
	UpdatedAt    int64  `db:"updated_at"`
}

func rowToUser(r userRow) domain.User {
	return domain.User{
		ID:           r.ID,
		Name:         r.Name,
		PasswordHash: r.PasswordHash,
		Role:         domain.Role(r.Role).Normalized(),
		CreatedAt:    time.Unix(r.CreatedAt, 0).UTC(),
		UpdatedAt:    time.Unix(r.UpdatedAt, 0).UTC(),
	}
}

// Create 持久化账号。
func (r *UserRepository) Create(ctx context.Context, u domain.User) error {
	now := time.Now().Unix()
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO app_user (id, name, password_hash, role, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		u.ID, u.Name, u.PasswordHash, string(u.Role.Normalized()), now, now)
	if err != nil {
		return fmt.Errorf("user create: %w", err)
	}
	return nil
}

func (r *UserRepository) GetByID(ctx context.Context, id string) (domain.User, bool, error) {
	var row userRow
	err := r.db.GetContext(ctx, &row,
		`SELECT id, name, password_hash, role, created_at, updated_at FROM app_user WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, false, nil
	}
	if err != nil {
		return domain.User{}, false, fmt.Errorf("user get by id: %w", err)
	}
	return rowToUser(row), true, nil
}

// ListAll 返回全部账号（含口令哈希，供登录遍历与唯一性校验）。
func (r *UserRepository) ListAll(ctx context.Context) ([]domain.User, error) {
	var rows []userRow
	err := r.db.SelectContext(ctx, &rows,
		`SELECT id, name, password_hash, role, created_at, updated_at FROM app_user ORDER BY created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("user list: %w", err)
	}
	users := make([]domain.User, 0, len(rows))
	for _, row := range rows {
		users = append(users, rowToUser(row))
	}
	return users, nil
}

func (r *UserRepository) UpdatePassword(ctx context.Context, id, passwordHash string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE app_user SET password_hash = ?, updated_at = ? WHERE id = ?`,
		passwordHash, time.Now().Unix(), id)
	if err != nil {
		return fmt.Errorf("user update password: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrUserNotFound
	}
	return nil
}

// UpdateProfile 更新显示名与角色。
func (r *UserRepository) UpdateProfile(ctx context.Context, id, name string, role domain.Role) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE app_user SET name = ?, role = ?, updated_at = ? WHERE id = ?`,
		name, string(role.Normalized()), time.Now().Unix(), id)
	if err != nil {
		return fmt.Errorf("user update profile: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrUserNotFound
	}
	return nil
}

// Delete 在事务内级联删除账号名下所有业务数据、会话以及账号本身。
func (r *UserRepository) Delete(ctx context.Context, id string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("user delete: begin: %w", err)
	}
	defer tx.Rollback()

	for _, tbl := range ownedTables {
		// 表名来自固定常量，非用户输入，拼接安全。
		if _, err := tx.ExecContext(ctx,
			fmt.Sprintf("DELETE FROM %s WHERE user_id = ?", tbl), id); err != nil {
			return fmt.Errorf("user delete %s: %w", tbl, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM session WHERE user_id = ?`, id); err != nil {
		return fmt.Errorf("user delete sessions: %w", err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM app_user WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("user delete row: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrUserNotFound
	}
	return tx.Commit()
}

func (r *UserRepository) CountAll(ctx context.Context) (int, error) {
	var n int
	if err := r.db.GetContext(ctx, &n, `SELECT COUNT(*) FROM app_user`); err != nil {
		return 0, fmt.Errorf("user count: %w", err)
	}
	return n, nil
}
```

- [ ] **Step 4: 跑测试确认通过**

Run（`backend/`）：`go test ./internal/infrastructure/repository/ -run TestUserRepository`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add backend/internal/infrastructure/repository/user_repo.go backend/internal/infrastructure/repository/user_repo_test.go
git commit -m "feat(auth): user repo ListAll/UpdateProfile/Delete on name column

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

### Task 3: 认证服务（口令登录 + 改口令 + 引导）

`AuthService` 改为遍历比对口令登录、移除注册、改口令带唯一性校验，并用一次性标记把遗留 admin 口令置为 `admin12345`。

**Files:**
- Modify: `backend/internal/application/auth_service.go`
- Create: `backend/internal/application/account_bootstrap.go`
- Test: `backend/internal/application/auth_service_test.go`
- Test: `backend/internal/application/auth_bootstrap_test.go`

**Interfaces:**
- Consumes: `domain` 校验/错误（Task 1）；`UserStore`（下面新定义，由 `UserRepository` 实现，Task 2 已具备全部方法）。
- Produces:
  - `application.UserStore` 接口：`Create / GetByID / ListAll / UpdatePassword / UpdateProfile / Delete / CountAll`（删除 `GetByUsername`）。
  - `(*AuthService).Login(ctx, passphrase string) (domain.User, string, error)`
  - `(*AuthService).Authenticate(ctx, token string) (domain.User, error)`（不变）
  - `(*AuthService).Logout(ctx, token string) error`（不变）
  - `(*AuthService).ChangePassphrase(ctx, userID, oldPassphrase, newPassphrase string) error`
  - 删除 `(*AuthService).Register`、`(*AuthService).EnsureAdmin`、`AdminBootstrap`。
  - `application.passphraseTaken(accounts []domain.User, passphrase, excludeID string) bool`（包内 helper，供 ChangePassphrase 与 AccountService 复用）。
  - `application.BootstrapAdminID`（常量保留）。
  - `application.FlagStore` 接口：`Get(ctx, key string) (json.RawMessage, bool, error)`、`Set(ctx, key string, value json.RawMessage) error`（由 `SettingsRepository` 实现）。
  - `application.EnsurePassphraseAdmin(ctx, users UserStore, flags FlagStore, defaultPassphrase string) (adminID string, err error)`。

- [ ] **Step 1: 重写 `auth_service_test.go`（先红）**

整文件替换为：

```go
package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"market-backend/internal/domain"

	"golang.org/x/crypto/bcrypt"
)

// --- 内存假 store ---

type fakeUserStore struct {
	byID map[string]domain.User
	seq  int
}

func newFakeUserStore() *fakeUserStore {
	return &fakeUserStore{byID: map[string]domain.User{}}
}

func (f *fakeUserStore) Create(_ context.Context, u domain.User) error {
	f.seq++
	u.CreatedAt = time.Unix(int64(f.seq), 0)
	u.UpdatedAt = u.CreatedAt
	f.byID[u.ID] = u
	return nil
}
func (f *fakeUserStore) GetByID(_ context.Context, id string) (domain.User, bool, error) {
	u, ok := f.byID[id]
	return u, ok, nil
}
func (f *fakeUserStore) ListAll(_ context.Context) ([]domain.User, error) {
	out := make([]domain.User, 0, len(f.byID))
	for _, u := range f.byID {
		out = append(out, u)
	}
	return out, nil
}
func (f *fakeUserStore) UpdatePassword(_ context.Context, id, hash string) error {
	u, ok := f.byID[id]
	if !ok {
		return domain.ErrUserNotFound
	}
	u.PasswordHash = hash
	f.byID[id] = u
	return nil
}
func (f *fakeUserStore) UpdateProfile(_ context.Context, id, name string, role domain.Role) error {
	u, ok := f.byID[id]
	if !ok {
		return domain.ErrUserNotFound
	}
	u.Name = name
	u.Role = role.Normalized()
	f.byID[id] = u
	return nil
}
func (f *fakeUserStore) Delete(_ context.Context, id string) error {
	if _, ok := f.byID[id]; !ok {
		return domain.ErrUserNotFound
	}
	delete(f.byID, id)
	return nil
}
func (f *fakeUserStore) CountAll(_ context.Context) (int, error) { return len(f.byID), nil }

// 测试辅助：直接塞一个带哈希口令的账号。
func (f *fakeUserStore) seed(t *testing.T, id, name, passphrase string, role domain.Role) {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(passphrase), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	_ = f.Create(context.Background(), domain.User{ID: id, Name: name, PasswordHash: string(h), Role: role})
}

type fakeSessionStore struct {
	byHash map[string]domain.Session
	byID   map[string]domain.Session
}

func newFakeSessionStore() *fakeSessionStore {
	return &fakeSessionStore{byHash: map[string]domain.Session{}, byID: map[string]domain.Session{}}
}
func (f *fakeSessionStore) Create(_ context.Context, s domain.Session) error {
	f.byHash[s.TokenHash] = s
	f.byID[s.ID] = s
	return nil
}
func (f *fakeSessionStore) GetByTokenHash(_ context.Context, h string) (domain.Session, bool, error) {
	s, ok := f.byHash[h]
	return s, ok, nil
}
func (f *fakeSessionStore) Touch(_ context.Context, id string, lastSeen, expiresAt time.Time) error {
	s := f.byID[id]
	s.LastSeenAt = lastSeen
	s.ExpiresAt = expiresAt
	f.byID[id] = s
	f.byHash[s.TokenHash] = s
	return nil
}
func (f *fakeSessionStore) Delete(_ context.Context, h string) error {
	s, ok := f.byHash[h]
	if ok {
		delete(f.byHash, h)
		delete(f.byID, s.ID)
	}
	return nil
}

func newAuthServiceForTest() (*AuthService, *fakeUserStore, *fakeSessionStore) {
	us := newFakeUserStore()
	ss := newFakeSessionStore()
	return NewAuthService(AuthServiceArgs{Users: us, Sessions: ss}), us, ss
}

// --- 测试 ---

func TestAuthService_LoginByPassphrase(t *testing.T) {
	svc, us, _ := newAuthServiceForTest()
	ctx := context.Background()
	us.seed(t, "admin1", "管理员", "admin12345", domain.RoleAdmin)
	us.seed(t, "user1", "老王", "user-secret", domain.RoleUser)

	// 命中 admin
	u, token, err := svc.Login(ctx, "admin12345")
	if err != nil {
		t.Fatalf("Login admin: %v", err)
	}
	if u.ID != "admin1" || u.Role != domain.RoleAdmin {
		t.Fatalf("wrong account matched: %+v", u)
	}
	if token == "" || u.PasswordHash != "" {
		t.Fatalf("token empty or hash leaked: token=%q hash=%q", token, u.PasswordHash)
	}
	// 命中 user
	u2, _, err := svc.Login(ctx, "user-secret")
	if err != nil || u2.ID != "user1" {
		t.Fatalf("Login user: %+v err=%v", u2, err)
	}
	// 错误口令
	if _, _, err := svc.Login(ctx, "nope-nope"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
}

func TestAuthService_AuthenticateExpired(t *testing.T) {
	svc, us, ss := newAuthServiceForTest()
	ctx := context.Background()
	us.seed(t, "u1", "甲", "secret-xx", domain.RoleUser)
	raw := "rawtoken"
	_ = ss.Create(ctx, domain.Session{
		ID: "s1", TokenHash: HashToken(raw), UserID: "u1",
		CreatedAt: time.Now().Add(-48 * time.Hour), ExpiresAt: time.Now().Add(-time.Hour), LastSeenAt: time.Now().Add(-48 * time.Hour),
	})
	if _, err := svc.Authenticate(ctx, raw); !errors.Is(err, domain.ErrSessionExpired) {
		t.Fatalf("expected ErrSessionExpired, got %v", err)
	}
}

func TestAuthService_LogoutAndChangePassphrase(t *testing.T) {
	svc, us, _ := newAuthServiceForTest()
	ctx := context.Background()
	us.seed(t, "u1", "甲", "old-secret", domain.RoleUser)
	us.seed(t, "u2", "乙", "other-secret", domain.RoleUser)

	_, token, _ := svc.Login(ctx, "old-secret")
	if err := svc.Logout(ctx, token); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := svc.Authenticate(ctx, token); !errors.Is(err, domain.ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound after logout, got %v", err)
	}

	if err := svc.ChangePassphrase(ctx, "u1", "old-secret", "new-secret"); err != nil {
		t.Fatalf("ChangePassphrase: %v", err)
	}
	if _, _, err := svc.Login(ctx, "new-secret"); err != nil {
		t.Fatalf("login with new passphrase: %v", err)
	}
	// 旧口令错误
	if err := svc.ChangePassphrase(ctx, "u1", "wrong-old", "another-secret"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
	// 新口令太短
	if err := svc.ChangePassphrase(ctx, "u1", "new-secret", "123"); !errors.Is(err, domain.ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase, got %v", err)
	}
	// 新口令撞了 u2 的口令
	if err := svc.ChangePassphrase(ctx, "u1", "new-secret", "other-secret"); !errors.Is(err, domain.ErrPassphraseTaken) {
		t.Fatalf("expected ErrPassphraseTaken, got %v", err)
	}
}
```

- [ ] **Step 2: 重写 `auth_bootstrap_test.go`（先红）**

整文件替换为：

```go
package application

import (
	"context"
	"encoding/json"
	"testing"

	"market-backend/internal/domain"
)

// 内存假 FlagStore
type fakeFlags struct{ m map[string]json.RawMessage }

func newFakeFlags() *fakeFlags { return &fakeFlags{m: map[string]json.RawMessage{}} }
func (f *fakeFlags) Get(_ context.Context, key string) (json.RawMessage, bool, error) {
	v, ok := f.m[key]
	return v, ok, nil
}
func (f *fakeFlags) Set(_ context.Context, key string, value json.RawMessage) error {
	f.m[key] = value
	return nil
}

func TestEnsurePassphraseAdmin_EmptyDBCreatesAdmin(t *testing.T) {
	us := newFakeUserStore()
	flags := newFakeFlags()
	ctx := context.Background()

	id, err := EnsurePassphraseAdmin(ctx, us, flags, "admin12345")
	if err != nil {
		t.Fatalf("EnsurePassphraseAdmin: %v", err)
	}
	if id != BootstrapAdminID {
		t.Fatalf("expected fixed admin id, got %q", id)
	}
	admin, found, _ := us.GetByID(ctx, BootstrapAdminID)
	if !found || admin.Role != domain.RoleAdmin || admin.Name == "" {
		t.Fatalf("admin not created: %+v found=%v", admin, found)
	}

	svc := NewAuthService(AuthServiceArgs{Users: us, Sessions: newFakeSessionStore()})
	if _, _, err := svc.Login(ctx, "admin12345"); err != nil {
		t.Fatalf("admin should log in with default passphrase: %v", err)
	}
}

func TestEnsurePassphraseAdmin_LegacyAdminResetOnce(t *testing.T) {
	us := newFakeUserStore()
	flags := newFakeFlags()
	ctx := context.Background()
	// 遗留 admin：固定 ID、空 name、旧口令。
	us.seed(t, BootstrapAdminID, "", "old-admin-pw", domain.RoleAdmin)

	if _, err := EnsurePassphraseAdmin(ctx, us, flags, "admin12345"); err != nil {
		t.Fatalf("EnsurePassphraseAdmin: %v", err)
	}
	admin, _, _ := us.GetByID(ctx, BootstrapAdminID)
	if admin.Name == "" {
		t.Fatalf("legacy admin name should be backfilled")
	}
	svc := NewAuthService(AuthServiceArgs{Users: us, Sessions: newFakeSessionStore()})
	if _, _, err := svc.Login(ctx, "admin12345"); err != nil {
		t.Fatalf("legacy admin should log in with admin12345: %v", err)
	}

	// admin 改了自己的口令后，再次引导不得覆盖回 admin12345（标记已置）。
	_ = svc.ChangePassphrase(ctx, BootstrapAdminID, "admin12345", "my-own-pw")
	if _, err := EnsurePassphraseAdmin(ctx, us, flags, "admin12345"); err != nil {
		t.Fatalf("second EnsurePassphraseAdmin: %v", err)
	}
	if _, _, err := svc.Login(ctx, "admin12345"); err == nil {
		t.Fatalf("admin12345 should no longer work after admin changed it")
	}
	if _, _, err := svc.Login(ctx, "my-own-pw"); err != nil {
		t.Fatalf("admin's own passphrase should work: %v", err)
	}
}
```

- [ ] **Step 3: 跑测试确认红**

Run（`backend/`）：`go test ./internal/application/ -run 'TestAuthService|TestEnsurePassphraseAdmin'`
Expected: 编译失败（`Login` 签名不符、`ChangePassphrase`/`EnsurePassphraseAdmin`/`FlagStore` 未定义）。

- [ ] **Step 4: 重写 `auth_service.go`**

整文件替换为（保留 token/session 逻辑，改 Login/ChangePassphrase，删 Register/EnsureAdmin，更新 UserStore 接口，新增 passphraseTaken）：

```go
package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"market-backend/internal/domain"
)

const (
	// BootstrapAdminID 是预置管理员的固定 ID，便于幂等初始化与回填。
	BootstrapAdminID = "00000000-0000-0000-0000-000000000001"

	sessionTTL           = 30 * 24 * time.Hour
	sessionTouchInterval = time.Hour
)

type UserStore interface {
	Create(ctx context.Context, u domain.User) error
	GetByID(ctx context.Context, id string) (domain.User, bool, error)
	ListAll(ctx context.Context) ([]domain.User, error)
	UpdatePassword(ctx context.Context, id, passwordHash string) error
	UpdateProfile(ctx context.Context, id, name string, role domain.Role) error
	Delete(ctx context.Context, id string) error
	CountAll(ctx context.Context) (int, error)
}

type SessionStore interface {
	Create(ctx context.Context, s domain.Session) error
	GetByTokenHash(ctx context.Context, tokenHash string) (domain.Session, bool, error)
	Touch(ctx context.Context, id string, lastSeen, expiresAt time.Time) error
	Delete(ctx context.Context, tokenHash string) error
}

type AuthService struct {
	users    UserStore
	sessions SessionStore
}

type AuthServiceArgs struct {
	Users    UserStore
	Sessions SessionStore
}

func NewAuthService(args AuthServiceArgs) *AuthService {
	return &AuthService{users: args.Users, sessions: args.Sessions}
}

// HashToken 返回会话 token 原文的 sha-256 十六进制串（库里只存这个）。
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("auth: token rand: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// passphraseTaken 判断给定口令是否已被某账号占用（excludeID 跳过自身）。
func passphraseTaken(accounts []domain.User, passphrase, excludeID string) bool {
	for _, a := range accounts {
		if a.ID == excludeID {
			continue
		}
		if bcrypt.CompareHashAndPassword([]byte(a.PasswordHash), []byte(passphrase)) == nil {
			return true
		}
	}
	return false
}

func (s *AuthService) issueSession(ctx context.Context, userID string) (string, error) {
	raw, err := newToken()
	if err != nil {
		return "", err
	}
	now := time.Now()
	sess := domain.Session{
		ID:         uuid.NewString(),
		TokenHash:  HashToken(raw),
		UserID:     userID,
		CreatedAt:  now,
		ExpiresAt:  now.Add(sessionTTL),
		LastSeenAt: now,
	}
	if err := s.sessions.Create(ctx, sess); err != nil {
		return "", err
	}
	return raw, nil
}

// Login 遍历账号比对口令，命中则签发会话。口令即身份。
func (s *AuthService) Login(ctx context.Context, passphrase string) (domain.User, string, error) {
	accounts, err := s.users.ListAll(ctx)
	if err != nil {
		return domain.User{}, "", err
	}
	for _, a := range accounts {
		if bcrypt.CompareHashAndPassword([]byte(a.PasswordHash), []byte(passphrase)) == nil {
			token, err := s.issueSession(ctx, a.ID)
			if err != nil {
				return domain.User{}, "", err
			}
			a.PasswordHash = ""
			return a, token, nil
		}
	}
	return domain.User{}, "", domain.ErrInvalidCredentials
}

// Authenticate 用 token 原文换取用户；过期返回 ErrSessionExpired，未知返回 ErrSessionNotFound。
func (s *AuthService) Authenticate(ctx context.Context, rawToken string) (domain.User, error) {
	if rawToken == "" {
		return domain.User{}, domain.ErrSessionNotFound
	}
	hash := HashToken(rawToken)
	sess, found, err := s.sessions.GetByTokenHash(ctx, hash)
	if err != nil {
		return domain.User{}, err
	}
	if !found {
		return domain.User{}, domain.ErrSessionNotFound
	}
	now := time.Now()
	if now.After(sess.ExpiresAt) {
		_ = s.sessions.Delete(ctx, hash)
		return domain.User{}, domain.ErrSessionExpired
	}
	if now.Sub(sess.LastSeenAt) > sessionTouchInterval {
		_ = s.sessions.Touch(ctx, sess.ID, now, now.Add(sessionTTL))
	}
	user, found, err := s.users.GetByID(ctx, sess.UserID)
	if err != nil {
		return domain.User{}, err
	}
	if !found {
		return domain.User{}, domain.ErrSessionNotFound
	}
	user.PasswordHash = ""
	return user, nil
}

func (s *AuthService) Logout(ctx context.Context, rawToken string) error {
	return s.sessions.Delete(ctx, HashToken(rawToken))
}

// ChangePassphrase 校验旧口令后设新口令；新口令需通过校验且全局唯一。
func (s *AuthService) ChangePassphrase(ctx context.Context, userID, oldPassphrase, newPassphrase string) error {
	user, found, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if !found {
		return domain.ErrUserNotFound
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassphrase)) != nil {
		return domain.ErrInvalidCredentials
	}
	if err := domain.ValidatePassphrase(newPassphrase); err != nil {
		return err
	}
	accounts, err := s.users.ListAll(ctx)
	if err != nil {
		return err
	}
	if passphraseTaken(accounts, newPassphrase, userID) {
		return domain.ErrPassphraseTaken
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassphrase), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("auth: hash passphrase: %w", err)
	}
	return s.users.UpdatePassword(ctx, userID, string(hash))
}
```

- [ ] **Step 5: 写 `account_bootstrap.go`**

```go
package application

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"golang.org/x/crypto/bcrypt"

	"market-backend/internal/domain"
)

// FlagStore 是引导用的一次性标记存储（由 SettingsRepository 实现）。
type FlagStore interface {
	Get(ctx context.Context, key string) (json.RawMessage, bool, error)
	Set(ctx context.Context, key string, value json.RawMessage) error
}

const passphraseBootstrapFlag = "passphrase_bootstrap"

func bootstrapLog(format string, args ...any) {
	log.Printf("[bootstrap] "+format, args...)
}

// EnsurePassphraseAdmin 保证存在可登录的管理员：
//   - 空库：新建固定 ID 的管理员，口令为 defaultPassphrase。
//   - 非空库且未做过迁移：把遗留管理员（固定 ID）的口令一次性置为 defaultPassphrase，
//     补全空 name，然后写下标记，之后不再覆盖（admin 可自行改口令）。
//
// 返回管理员 ID（始终为 BootstrapAdminID）。
func EnsurePassphraseAdmin(ctx context.Context, users UserStore, flags FlagStore, defaultPassphrase string) (string, error) {
	n, err := users.CountAll(ctx)
	if err != nil {
		return "", err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(defaultPassphrase), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("bootstrap: hash passphrase: %w", err)
	}

	if n == 0 {
		admin := domain.User{
			ID:           BootstrapAdminID,
			Name:         "管理员",
			PasswordHash: string(hash),
			Role:         domain.RoleAdmin,
		}
		if err := users.Create(ctx, admin); err != nil {
			return "", err
		}
		bootstrapLog("created admin account with default passphrase %q (please change after first login)", defaultPassphrase)
		return BootstrapAdminID, nil
	}

	// 非空库：仅当标记未置时，一次性重置遗留管理员口令。
	if _, done, err := flags.Get(ctx, passphraseBootstrapFlag); err != nil {
		return "", err
	} else if !done {
		if admin, found, err := users.GetByID(ctx, BootstrapAdminID); err != nil {
			return "", err
		} else if found {
			name := admin.Name
			if name == "" {
				name = "管理员"
			}
			if err := users.UpdateProfile(ctx, BootstrapAdminID, name, domain.RoleAdmin); err != nil {
				return "", err
			}
			if err := users.UpdatePassword(ctx, BootstrapAdminID, string(hash)); err != nil {
				return "", err
			}
			bootstrapLog("reset legacy admin passphrase to default %q (one-time; change after login)", defaultPassphrase)
		}
		if err := flags.Set(ctx, passphraseBootstrapFlag, json.RawMessage(`{"done":true}`)); err != nil {
			return "", err
		}
	}
	return BootstrapAdminID, nil
}
```

- [ ] **Step 6: 跑测试确认通过**

Run（`backend/`）：`go test ./internal/application/ -run 'TestAuthService|TestEnsurePassphraseAdmin'`
Expected: PASS。

- [ ] **Step 7: 提交**

```bash
git add backend/internal/application/auth_service.go backend/internal/application/account_bootstrap.go backend/internal/application/auth_service_test.go backend/internal/application/auth_bootstrap_test.go
git commit -m "feat(auth): passphrase login, self-change, one-time admin bootstrap

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

### Task 4: 账号管理服务（AccountService）

新增 admin 账号 CRUD 的业务逻辑，含口令唯一性与"最后一个 admin"护栏。

**Files:**
- Create: `backend/internal/application/account_service.go`
- Test: `backend/internal/application/account_service_test.go`

**Interfaces:**
- Consumes: `UserStore`（Task 3）、`passphraseTaken`（Task 3）、`domain` 校验/错误。
- Produces:
  - `application.CreateAccountInput{ Name string; Role domain.Role; Passphrase string }`
  - `application.UpdateAccountInput{ Name *string; Role *domain.Role; Passphrase *string }`
  - `(*AccountService).List(ctx) ([]domain.User, error)`（返回项的 `PasswordHash` 置空）
  - `(*AccountService).Create(ctx, in CreateAccountInput) (domain.User, error)`
  - `(*AccountService).Update(ctx, id string, in UpdateAccountInput) error`
  - `(*AccountService).Delete(ctx, id string) error`
  - `NewAccountService(users UserStore) *AccountService`

- [ ] **Step 1: 写 `account_service_test.go`（先红）**

```go
package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
)

func strptr(s string) *string      { return &s }
func roleptr(r domain.Role) *domain.Role { return &r }

func newAccountServiceForTest() (*AccountService, *fakeUserStore) {
	us := newFakeUserStore()
	return NewAccountService(us), us
}

func TestAccountService_CreateValidatesAndHashes(t *testing.T) {
	svc, us := newAccountServiceForTest()
	ctx := context.Background()

	acc, err := svc.Create(ctx, CreateAccountInput{Name: "老王", Role: domain.RoleUser, Passphrase: "secret-1"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if acc.ID == "" || acc.Name != "老王" || acc.Role != domain.RoleUser {
		t.Fatalf("unexpected account: %+v", acc)
	}
	if acc.PasswordHash != "" {
		t.Fatalf("hash must not leak: %q", acc.PasswordHash)
	}
	stored, _, _ := us.GetByID(ctx, acc.ID)
	if stored.PasswordHash == "" || stored.PasswordHash == "secret-1" {
		t.Fatalf("passphrase not hashed: %q", stored.PasswordHash)
	}

	// 名字非法
	if _, err := svc.Create(ctx, CreateAccountInput{Name: "  ", Role: domain.RoleUser, Passphrase: "secret-1"}); !errors.Is(err, domain.ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName, got %v", err)
	}
	// 口令太短
	if _, err := svc.Create(ctx, CreateAccountInput{Name: "x", Role: domain.RoleUser, Passphrase: "123"}); !errors.Is(err, domain.ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase, got %v", err)
	}
	// 口令撞已有
	if _, err := svc.Create(ctx, CreateAccountInput{Name: "y", Role: domain.RoleUser, Passphrase: "secret-1"}); !errors.Is(err, domain.ErrPassphraseTaken) {
		t.Fatalf("expected ErrPassphraseTaken, got %v", err)
	}
}

func TestAccountService_ListMasksHash(t *testing.T) {
	svc, us := newAccountServiceForTest()
	ctx := context.Background()
	us.seed(t, "a1", "管理员", "admin12345", domain.RoleAdmin)
	list, err := svc.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("List = %+v err=%v", list, err)
	}
	if list[0].PasswordHash != "" {
		t.Fatalf("hash leaked in list: %q", list[0].PasswordHash)
	}
}

func TestAccountService_UpdateNameRolePassphrase(t *testing.T) {
	svc, us := newAccountServiceForTest()
	ctx := context.Background()
	us.seed(t, "a1", "管理员", "admin12345", domain.RoleAdmin)
	us.seed(t, "u1", "老王", "user-secret", domain.RoleUser)

	// 改名
	if err := svc.Update(ctx, "u1", UpdateAccountInput{Name: strptr("小王")}); err != nil {
		t.Fatalf("rename: %v", err)
	}
	got, _, _ := us.GetByID(ctx, "u1")
	if got.Name != "小王" {
		t.Fatalf("name not updated: %+v", got)
	}
	// 重置口令（撞 admin 口令应拒）
	if err := svc.Update(ctx, "u1", UpdateAccountInput{Passphrase: strptr("admin12345")}); !errors.Is(err, domain.ErrPassphraseTaken) {
		t.Fatalf("expected ErrPassphraseTaken, got %v", err)
	}
	// 重置口令为新值
	if err := svc.Update(ctx, "u1", UpdateAccountInput{Passphrase: strptr("brand-new")}); err != nil {
		t.Fatalf("reset passphrase: %v", err)
	}
	svcAuth := NewAuthService(AuthServiceArgs{Users: us, Sessions: newFakeSessionStore()})
	if _, _, err := svcAuth.Login(ctx, "brand-new"); err != nil {
		t.Fatalf("login with reset passphrase: %v", err)
	}
	// 非法名字
	if err := svc.Update(ctx, "u1", UpdateAccountInput{Name: strptr("")}); !errors.Is(err, domain.ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName, got %v", err)
	}
}

func TestAccountService_LastAdminGuards(t *testing.T) {
	svc, us := newAccountServiceForTest()
	ctx := context.Background()
	us.seed(t, "a1", "唯一管理员", "admin12345", domain.RoleAdmin)
	us.seed(t, "u1", "老王", "user-secret", domain.RoleUser)

	// 删唯一 admin → 拒
	if err := svc.Delete(ctx, "a1"); !errors.Is(err, domain.ErrLastAdmin) {
		t.Fatalf("expected ErrLastAdmin on delete, got %v", err)
	}
	// 把唯一 admin 降级 → 拒
	if err := svc.Update(ctx, "a1", UpdateAccountInput{Role: roleptr(domain.RoleUser)}); !errors.Is(err, domain.ErrLastAdmin) {
		t.Fatalf("expected ErrLastAdmin on demote, got %v", err)
	}
	// 删 user → 可
	if err := svc.Delete(ctx, "u1"); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	// 删不存在 → ErrUserNotFound
	if err := svc.Delete(ctx, "ghost"); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}
}
```

- [ ] **Step 2: 跑测试确认红**

Run（`backend/`）：`go test ./internal/application/ -run TestAccountService`
Expected: 编译失败（`AccountService`/`CreateAccountInput`/`UpdateAccountInput` 未定义）。

- [ ] **Step 3: 写 `account_service.go`**

```go
package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"market-backend/internal/domain"
)

type AccountService struct {
	users UserStore
}

func NewAccountService(users UserStore) *AccountService {
	return &AccountService{users: users}
}

type CreateAccountInput struct {
	Name       string
	Role       domain.Role
	Passphrase string
}

type UpdateAccountInput struct {
	Name       *string
	Role       *domain.Role
	Passphrase *string
}

// List 返回全部账号，去除口令哈希。
func (s *AccountService) List(ctx context.Context) ([]domain.User, error) {
	accounts, err := s.users.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	for i := range accounts {
		accounts[i].PasswordHash = ""
	}
	return accounts, nil
}

// Create 新建账号（user 或 admin）。
func (s *AccountService) Create(ctx context.Context, in CreateAccountInput) (domain.User, error) {
	if err := domain.ValidateName(in.Name); err != nil {
		return domain.User{}, err
	}
	if err := domain.ValidatePassphrase(in.Passphrase); err != nil {
		return domain.User{}, err
	}
	accounts, err := s.users.ListAll(ctx)
	if err != nil {
		return domain.User{}, err
	}
	if passphraseTaken(accounts, in.Passphrase, "") {
		return domain.User{}, domain.ErrPassphraseTaken
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Passphrase), bcrypt.DefaultCost)
	if err != nil {
		return domain.User{}, fmt.Errorf("account: hash passphrase: %w", err)
	}
	acc := domain.User{
		ID:           uuid.NewString(),
		Name:         in.Name,
		PasswordHash: string(hash),
		Role:         in.Role.Normalized(),
	}
	if err := s.users.Create(ctx, acc); err != nil {
		return domain.User{}, err
	}
	acc.PasswordHash = ""
	return acc, nil
}

// Update 改名/改角色/重置口令（任一可选）。
func (s *AccountService) Update(ctx context.Context, id string, in UpdateAccountInput) error {
	target, found, err := s.users.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		return domain.ErrUserNotFound
	}
	accounts, err := s.users.ListAll(ctx)
	if err != nil {
		return err
	}

	// 角色/名字：UpdateProfile 一次写入，需算出目标值。
	name := target.Name
	role := target.Role
	if in.Name != nil {
		if err := domain.ValidateName(*in.Name); err != nil {
			return err
		}
		name = *in.Name
	}
	if in.Role != nil {
		role = in.Role.Normalized()
		// 把最后一个 admin 降级为 user → 拒。
		if target.Role == domain.RoleAdmin && role != domain.RoleAdmin && countAdmins(accounts) <= 1 {
			return domain.ErrLastAdmin
		}
	}
	if in.Name != nil || in.Role != nil {
		if err := s.users.UpdateProfile(ctx, id, name, role); err != nil {
			return err
		}
	}

	if in.Passphrase != nil {
		if err := domain.ValidatePassphrase(*in.Passphrase); err != nil {
			return err
		}
		if passphraseTaken(accounts, *in.Passphrase, id) {
			return domain.ErrPassphraseTaken
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(*in.Passphrase), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("account: hash passphrase: %w", err)
		}
		if err := s.users.UpdatePassword(ctx, id, string(hash)); err != nil {
			return err
		}
	}
	return nil
}

// Delete 删除账号及名下数据；不得删除最后一个 admin。
func (s *AccountService) Delete(ctx context.Context, id string) error {
	target, found, err := s.users.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		return domain.ErrUserNotFound
	}
	accounts, err := s.users.ListAll(ctx)
	if err != nil {
		return err
	}
	if target.Role == domain.RoleAdmin && countAdmins(accounts) <= 1 {
		return domain.ErrLastAdmin
	}
	return s.users.Delete(ctx, id)
}

func countAdmins(accounts []domain.User) int {
	n := 0
	for _, a := range accounts {
		if a.Role.Normalized() == domain.RoleAdmin {
			n++
		}
	}
	return n
}
```

- [ ] **Step 4: 跑测试确认通过**

Run（`backend/`）：`go test ./internal/application/ -run TestAccountService`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add backend/internal/application/account_service.go backend/internal/application/account_service_test.go
git commit -m "feat(auth): account management service with last-admin guards

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

### Task 5: HTTP 层 + 路由 + main 装配（后端收口）

接入口令登录/改口令/账号管理的 HTTP 接口，更新中间件与路由，装配 main.go。本任务结束时后端整体 `go build ./...` 与 `go test ./...` 必须全绿。

**Files:**
- Modify: `backend/internal/interfaces/http/middleware_auth.go`
- Modify: `backend/internal/interfaces/http/handlers_auth.go`
- Create: `backend/internal/interfaces/http/handlers_accounts.go`
- Modify: `backend/internal/interfaces/http/router.go`
- Modify: `backend/main.go`
- Test: `backend/internal/interfaces/http/testauth_test.go`
- Test: `backend/internal/interfaces/http/handlers_auth_test.go`
- Create: `backend/internal/interfaces/http/handlers_accounts_test.go`
- Test: `backend/internal/interfaces/http/router_test.go`（仅按需修复对旧接口的引用）

**Interfaces:**
- Consumes: `application.AuthService`（Login/Authenticate/Logout/ChangePassphrase）、`application.AccountService`（List/Create/Update/Delete）、`application.EnsurePassphraseAdmin`。
- Produces:
  - HTTP `AuthUseCase` 接口：`Login(ctx, passphrase) (domain.User,string,error)`、`Authenticate`、`Logout`、`ChangePassphrase(ctx, userID, old, new) error`（删 `Register`）。
  - HTTP `AccountUseCase` 接口：`List(ctx)([]domain.User,error)`、`Create(ctx, application.CreateAccountInput)(domain.User,error)`、`Update(ctx, id string, application.UpdateAccountInput) error`、`Delete(ctx, id string) error`。
  - `AccountHandler`（`NewAccountHandler(AccountUseCase) AccountHandler`），方法 `List/Create/Update/Delete`。
  - context key `ctxName`（替换 `ctxUsername`），`currentName(c)`。
  - 路由：移除 `POST /api/auth/register`；`POST /api/auth/change-password` → `POST /api/auth/change-passphrase`；新增 `GET/POST /api/accounts`、`PATCH/DELETE /api/accounts/:id`（在 `RequireAuth` 之后挂 `RequireAdmin()`）。
  - `RouterArgs` 新增字段 `AccountHandler AccountHandler` 与 `Accounts AccountUseCase`。
  - 响应：`{ "account": {id,name,role}, "token": ... }`（login）、`{id,name,role}`（me）。

- [ ] **Step 1: 改 `middleware_auth.go`**

替换 `AuthUseCase` 接口、context key 与取值函数：

```go
// AuthUseCase 是 HTTP 层依赖的认证用例（由 application.AuthService 实现）。
type AuthUseCase interface {
	Login(ctx context.Context, passphrase string) (domain.User, string, error)
	Authenticate(ctx context.Context, token string) (domain.User, error)
	Logout(ctx context.Context, token string) error
	ChangePassphrase(ctx context.Context, userID, oldPassphrase, newPassphrase string) error
}

const (
	ctxUserID   = "auth.userID"
	ctxUserRole = "auth.role"
	ctxName     = "auth.name"
)
```

把 `RequireAuth` 内 `c.Set(ctxUsername, user.Username)` 改为 `c.Set(ctxName, user.Name)`；把底部
```go
func currentUsername(c *gin.Context) string { return c.GetString(ctxUsername) }
```
改为
```go
func currentName(c *gin.Context) string { return c.GetString(ctxName) }
```
（`bearerToken`、`RequireAdmin`、`currentUserID`、`currentRole` 不变。）

- [ ] **Step 2: 改 `handlers_auth.go`**

整文件替换为：

```go
package httpapi

import (
	"errors"
	"net/http"

	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type AuthHandler struct {
	useCase AuthUseCase
}

func NewAuthHandler(useCase AuthUseCase) AuthHandler {
	return AuthHandler{useCase: useCase}
}

type accountResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

func toAccountResponse(u domain.User) accountResponse {
	return accountResponse{ID: u.ID, Name: u.Name, Role: string(u.Role.Normalized())}
}

type authResponse struct {
	Account accountResponse `json:"account"`
	Token   string          `json:"token"`
}

type loginRequest struct {
	Passphrase string `json:"passphrase"`
}

func (h AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	user, token, err := h.useCase.Login(c.Request.Context(), req.Passphrase)
	if err != nil {
		writeAuthError(c, err)
		return
	}
	c.JSON(http.StatusOK, authResponse{Account: toAccountResponse(user), Token: token})
}

// Me 直接用中间件写入 context 的身份，避免再查库。
func (h AuthHandler) Me(c *gin.Context) {
	c.JSON(http.StatusOK, accountResponse{
		ID:   currentUserID(c),
		Name: currentName(c),
		Role: currentRole(c),
	})
}

func (h AuthHandler) Logout(c *gin.Context) {
	if err := h.useCase.Logout(c.Request.Context(), bearerToken(c)); err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.Status(http.StatusNoContent)
}

type changePassphraseRequest struct {
	OldPassphrase string `json:"old_passphrase"`
	NewPassphrase string `json:"new_passphrase"`
}

func (h AuthHandler) ChangePassphrase(c *gin.Context) {
	var req changePassphraseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := h.useCase.ChangePassphrase(c.Request.Context(), currentUserID(c), req.OldPassphrase, req.NewPassphrase); err != nil {
		writeAuthError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func writeAuthError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidName), errors.Is(err, domain.ErrInvalidPassphrase):
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, domain.ErrPassphraseTaken):
		writeError(c, http.StatusConflict, "CONFLICT", "口令已被占用")
	case errors.Is(err, domain.ErrLastAdmin):
		writeError(c, http.StatusConflict, "CONFLICT", "不能删除或降级最后一个管理员")
	case errors.Is(err, domain.ErrUserNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "账号不存在")
	case errors.Is(err, domain.ErrInvalidCredentials):
		writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "口令错误")
	default:
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
	}
}
```

- [ ] **Step 3: 写 `handlers_accounts.go`**

```go
package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

// AccountUseCase 由 application.AccountService 实现。
type AccountUseCase interface {
	List(ctx context.Context) ([]domain.User, error)
	Create(ctx context.Context, in application.CreateAccountInput) (domain.User, error)
	Update(ctx context.Context, id string, in application.UpdateAccountInput) error
	Delete(ctx context.Context, id string) error
}

type AccountHandler struct {
	useCase AccountUseCase
}

func NewAccountHandler(useCase AccountUseCase) AccountHandler {
	return AccountHandler{useCase: useCase}
}

func (h AccountHandler) List(c *gin.Context) {
	accounts, err := h.useCase.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	out := make([]accountResponse, 0, len(accounts))
	for _, a := range accounts {
		out = append(out, toAccountResponse(a))
	}
	c.JSON(http.StatusOK, gin.H{"accounts": out})
}

type createAccountRequest struct {
	Name       string `json:"name"`
	Role       string `json:"role"`
	Passphrase string `json:"passphrase"`
}

func (h AccountHandler) Create(c *gin.Context) {
	var req createAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	acc, err := h.useCase.Create(c.Request.Context(), application.CreateAccountInput{
		Name:       req.Name,
		Role:       domain.Role(req.Role).Normalized(),
		Passphrase: req.Passphrase,
	})
	if err != nil {
		writeAuthError(c, err)
		return
	}
	c.JSON(http.StatusOK, toAccountResponse(acc))
}

type updateAccountRequest struct {
	Name       *string `json:"name"`
	Role       *string `json:"role"`
	Passphrase *string `json:"passphrase"`
}

func (h AccountHandler) Update(c *gin.Context) {
	var req updateAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	in := application.UpdateAccountInput{Name: req.Name, Passphrase: req.Passphrase}
	if req.Role != nil {
		r := domain.Role(*req.Role).Normalized()
		in.Role = &r
	}
	if err := h.useCase.Update(c.Request.Context(), c.Param("id"), in); err != nil {
		writeAuthError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h AccountHandler) Delete(c *gin.Context) {
	if err := h.useCase.Delete(c.Request.Context(), c.Param("id")); err != nil {
		writeAuthError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
```

- [ ] **Step 4: 改 `router.go`**

在 `RouterArgs` 结构体里，`Auth`/`AuthHandler` 字段附近新增：

```go
	Accounts       AccountUseCase
	AccountHandler AccountHandler
```

把公开路由块里的这两行：
```go
		api.POST("/auth/register", requireJSONContentType(), args.AuthHandler.Register)
		api.POST("/auth/login", requireJSONContentType(), args.AuthHandler.Login)
```
改为（删掉 register）：
```go
		api.POST("/auth/login", requireJSONContentType(), args.AuthHandler.Login)
```

把登录后区块里的：
```go
		api.POST("/auth/change-password", requireJSONContentType(), args.AuthHandler.ChangePassword)
```
改为：
```go
		api.POST("/auth/change-passphrase", requireJSONContentType(), args.AuthHandler.ChangePassphrase)
```

在 `api.POST("/auth/logout", ...)` 之后、业务路由之前，新增 admin 账号管理分组：
```go
		accounts := api.Group("/accounts")
		accounts.Use(RequireAdmin())
		accounts.GET("", args.AccountHandler.List)
		accounts.POST("", requireJSONContentType(), args.AccountHandler.Create)
		accounts.PATCH("/:id", requireJSONContentType(), args.AccountHandler.Update)
		accounts.DELETE("/:id", args.AccountHandler.Delete)
```

- [ ] **Step 5: 改 `main.go` 装配**

把这段（EnsureAdmin 引导）：
```go
	adminID, err := authService.EnsureAdmin(authBootstrapCtx, application.AdminBootstrap{
		Username: envOrDefault("ADMIN_USERNAME", "admin"),
		Password: os.Getenv("ADMIN_PASSWORD"),
	})
	if err != nil {
		log.Fatalf("ensure admin: %v", err)
	}
	if err := repository.BackfillOwnership(authBootstrapCtx, conn, adminID); err != nil {
		log.Fatalf("ownership backfill: %v", err)
	}

	settingsRepo := repository.NewSettingsRepository(conn)
	settingsService := application.NewSettingsService(settingsRepo)
```
改为（先建 settingsRepo 供引导用作 FlagStore，再引导）：
```go
	settingsRepo := repository.NewSettingsRepository(conn)
	settingsService := application.NewSettingsService(settingsRepo)

	accountService := application.NewAccountService(userRepo)
	adminID, err := application.EnsurePassphraseAdmin(authBootstrapCtx, userRepo, settingsRepo, "admin12345")
	if err != nil {
		log.Fatalf("ensure admin: %v", err)
	}
	if err := repository.BackfillOwnership(authBootstrapCtx, conn, adminID); err != nil {
		log.Fatalf("ownership backfill: %v", err)
	}
```
然后在 `httpapi.NewRouter(httpapi.RouterArgs{...})` 调用里，`Auth:` / `AuthHandler:` 附近新增：
```go
		Accounts:       accountService,
		AccountHandler: httpapi.NewAccountHandler(accountService),
```
删除 `main.go` 顶部不再使用的 import（若 `os` 仅被 `ADMIN_PASSWORD` 用到则保留——`os` 仍被其它 env 读取使用，无需删；编译器会提示未用 import，按提示清理）。

- [ ] **Step 6: 改 `testauth_test.go`**

把 `testAuth` 适配新 `AuthUseCase`：

```go
func newTestAuth(userID, role string) *testAuth {
	return &testAuth{user: domain.User{ID: userID, Name: userID, Role: domain.Role(role)}}
}

const testToken = "test-token"

func (a *testAuth) Login(_ context.Context, _ string) (domain.User, string, error) {
	return a.user, testToken, nil
}
func (a *testAuth) Authenticate(_ context.Context, token string) (domain.User, error) {
	if token != testToken {
		return domain.User{}, domain.ErrSessionNotFound
	}
	return a.user, nil
}
func (a *testAuth) Logout(_ context.Context, _ string) error                  { return nil }
func (a *testAuth) ChangePassphrase(_ context.Context, _, _, _ string) error { return nil }
```
（删除原 `Register`/`Login(_, _, _)`/`ChangePassword` 方法。其余 helper 不变。）

- [ ] **Step 7: 重写 `handlers_auth_test.go`**

整文件替换为（口令登录 + me + 改口令；移除注册/重复名）：

```go
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/domain"
)

// 内存假 AuthUseCase：口令 -> 账号。
type fakeAuth struct {
	byPassphrase map[string]domain.User
	tokens       map[string]domain.User
}

func newFakeAuth() *fakeAuth {
	f := &fakeAuth{byPassphrase: map[string]domain.User{}, tokens: map[string]domain.User{}}
	f.byPassphrase["admin12345"] = domain.User{ID: "a1", Name: "管理员", Role: domain.RoleAdmin}
	return f
}
func (f *fakeAuth) Login(_ context.Context, passphrase string) (domain.User, string, error) {
	u, ok := f.byPassphrase[passphrase]
	if !ok {
		return domain.User{}, "", domain.ErrInvalidCredentials
	}
	token := "tok-" + u.ID
	f.tokens[token] = u
	return u, token, nil
}
func (f *fakeAuth) Authenticate(_ context.Context, token string) (domain.User, error) {
	u, ok := f.tokens[token]
	if !ok {
		return domain.User{}, domain.ErrSessionNotFound
	}
	return u, nil
}
func (f *fakeAuth) Logout(_ context.Context, token string) error { delete(f.tokens, token); return nil }
func (f *fakeAuth) ChangePassphrase(_ context.Context, _, _, _ string) error { return nil }

func newRouterWithAuth(t *testing.T, auth AuthUseCase) http.Handler {
	t.Helper()
	return NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		Auth:             auth,
		AuthHandler:      NewAuthHandler(auth),
		AllowedOrigins:   []string{"*"},
	})
}

func postJSON(t *testing.T, r http.Handler, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestAuthLoginByPassphrase(t *testing.T) {
	r := newRouterWithAuth(t, newFakeAuth())
	rec := postJSON(t, r, "/api/auth/login", "", map[string]string{"passphrase": "admin12345"})
	if rec.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Token   string `json:"token"`
		Account struct {
			Name string `json:"name"`
			Role string `json:"role"`
		} `json:"account"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Token == "" || resp.Account.Name != "管理员" || resp.Account.Role != "admin" {
		t.Fatalf("unexpected login response: %s", rec.Body.String())
	}
}

func TestAuthLoginBadPassphraseReturns401(t *testing.T) {
	r := newRouterWithAuth(t, newFakeAuth())
	rec := postJSON(t, r, "/api/auth/login", "", map[string]string{"passphrase": "wrong-one"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestProtectedRouteRequiresToken(t *testing.T) {
	r := newRouterWithAuth(t, newFakeAuth())

	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	login := postJSON(t, r, "/api/auth/login", "", map[string]string{"passphrase": "admin12345"})
	var resp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(login.Body.Bytes(), &resp)

	req = httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+resp.Token)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with token, got %d body=%s", rec.Code, rec.Body.String())
	}
}
```

- [ ] **Step 8: 写 `handlers_accounts_test.go`**

```go
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeAccounts struct {
	created []application.CreateAccountInput
	deleted []string
}

func (f *fakeAccounts) List(_ context.Context) ([]domain.User, error) {
	return []domain.User{{ID: "a1", Name: "管理员", Role: domain.RoleAdmin}}, nil
}
func (f *fakeAccounts) Create(_ context.Context, in application.CreateAccountInput) (domain.User, error) {
	f.created = append(f.created, in)
	return domain.User{ID: "new1", Name: in.Name, Role: in.Role.Normalized()}, nil
}
func (f *fakeAccounts) Update(_ context.Context, _ string, _ application.UpdateAccountInput) error {
	return nil
}
func (f *fakeAccounts) Delete(_ context.Context, id string) error {
	f.deleted = append(f.deleted, id)
	return nil
}

// admin 身份的 router（testAuth role=admin 默认放行 RequireAdmin）。
func newAccountRouter(t *testing.T, acc AccountUseCase) http.Handler {
	t.Helper()
	auth := newTestAuth("u-admin", "admin")
	return authInject(NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		Auth:             auth,
		AuthHandler:      NewAuthHandler(auth),
		Accounts:         acc,
		AccountHandler:   NewAccountHandler(acc),
		AllowedOrigins:   []string{"*"},
	}))
}

func TestAccountsCreateAndList(t *testing.T) {
	fa := &fakeAccounts{}
	r := newAccountRouter(t, fa)

	rec := postJSON(t, r, "/api/accounts", "", map[string]string{"name": "老王", "role": "user", "passphrase": "secret-1"})
	if rec.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(fa.created) != 1 || fa.created[0].Name != "老王" || fa.created[0].Role != domain.RoleUser {
		t.Fatalf("create not forwarded: %+v", fa.created)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/accounts", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status=%d", rec.Code)
	}
	var resp struct {
		Accounts []struct {
			Name string `json:"name"`
		} `json:"accounts"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if len(resp.Accounts) != 1 || resp.Accounts[0].Name != "管理员" {
		t.Fatalf("unexpected list: %s", rec.Body.String())
	}
}

func TestAccountsRequireAdmin(t *testing.T) {
	// 普通 user 身份访问 /api/accounts → 403
	auth := newTestAuth("u-user", "user")
	r := authInject(NewRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		Auth:             auth,
		AuthHandler:      NewAuthHandler(auth),
		Accounts:         &fakeAccounts{},
		AccountHandler:   NewAccountHandler(&fakeAccounts{}),
		AllowedOrigins:   []string{"*"},
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/accounts", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin, got %d", rec.Code)
	}
}
```

- [ ] **Step 9: 修复 `router_test.go` 对旧接口的引用（按需）**

Run（`backend/`）：`go vet ./internal/interfaces/http/ 2>&1 | head -40`
若报 `router_test.go` 引用了 `register`/`change-password`/`Username`/旧 `Register` 等，逐处改为新路径与字段（例如把对 `/api/auth/register` 的断言删除或改为 `/api/auth/login` 口令体）。若无引用则跳过。

- [ ] **Step 10: 后端整体编译 + 测试全绿**

Run（`backend/`）：`go build ./...`
Expected: 无错误。

Run（`backend/`）：`go test ./...`
Expected: 全部 PASS。若有遗漏的旧引用（`Username`/`Register`/`ChangePassword`/`GetByUsername`/`EnsureAdmin`/`ValidatePassword` 等），按编译错误逐一修到新 API。

- [ ] **Step 11: 提交**

```bash
git add backend/internal/interfaces/http backend/main.go
git commit -m "feat(auth): passphrase HTTP endpoints + account admin API + wiring

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

### Task 6: 前端登录改口令

登录页改单口令框；auth 上下文/接口从 `username` 改为 `name` 与口令登录；顶栏显示账号名。

**Files:**
- Modify: `frontend/src/lib/auth-api.ts`
- Modify: `frontend/src/components/auth-context.ts`
- Modify: `frontend/src/components/auth-provider.tsx`
- Modify: `frontend/src/pages/LoginPage.tsx`
- Modify: `frontend/src/layouts/AppLayout.tsx`
- Test: `frontend/src/layouts/AppLayout.test.tsx`（按需修复对 `user.username` 的引用）

**Interfaces:**
- Produces:
  - `AuthUser = { id: string; name: string; role: string }`
  - `login(passphrase: string): Promise<AuthResponse>`，`AuthResponse = { account: AuthUser; token: string }`
  - `AuthContextValue.login: (passphrase: string) => Promise<void>`
  - `useAuth().user.name` 供 UI 显示。

- [ ] **Step 1: 改 `auth-api.ts`**

整文件替换为：

```ts
import { createClient } from './http'

export type AuthUser = {
  id: string
  name: string
  role: string
}

type AuthResponse = {
  account: AuthUser
  token: string
}

const client = createClient(15_000)

export async function login(passphrase: string): Promise<AuthResponse> {
  return (await client.post<AuthResponse>('/auth/login', { passphrase })).data
}

export async function fetchMe(): Promise<AuthUser> {
  return (await client.get<AuthUser>('/auth/me')).data
}

export async function logout(): Promise<void> {
  await client.post('/auth/logout')
}

export async function changePassphrase(oldPassphrase: string, newPassphrase: string): Promise<void> {
  await client.post('/auth/change-passphrase', {
    old_passphrase: oldPassphrase,
    new_passphrase: newPassphrase,
  })
}
```

- [ ] **Step 2: 改 `auth-context.ts`**

把 `AuthContextValue.login` 签名改为口令：

```ts
export type AuthContextValue = {
  user: AuthUser | null
  status: AuthStatus
  login: (passphrase: string) => Promise<void>
  logout: () => Promise<void>
}
```
（其余不变。）

- [ ] **Step 3: 改 `auth-provider.tsx`**

把 `login` 回调与 `res.user` 改名：

```tsx
  const login = useCallback(async (passphrase: string) => {
    const res = await loginApi(passphrase)
    setValidated({ token: res.token, user: res.account })
    setToken(res.token)
  }, [])
```
（`fetchMe` 返回的 `user` 仍是 `AuthUser`，其 `name` 字段名已更新，无需改其它逻辑。）

- [ ] **Step 4: 改 `LoginPage.tsx`**

把用户名+密码两个 state/输入框替换为单个口令框：

- 删除 `const [username, setUsername] = useState('')` 与 `const [password, setPassword] = useState('')`，改为 `const [passphrase, setPassphrase] = useState('')`。
- `handleSubmit` 内 `await login(username.trim(), password)` 改为 `await login(passphrase)`。
- 表单 JSX 改为单个字段：

```tsx
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="passphrase">口令</Label>
              <Input
                id="passphrase"
                type="password"
                autoComplete="current-password"
                autoFocus
                value={passphrase}
                onChange={(e) => setPassphrase(e.target.value)}
                required
              />
            </div>
```
（删除原 username、password 两个 `<div>` 字段块。）

- [ ] **Step 5: 改 `AppLayout.tsx` 顶栏显示名**

把 `UserMenu` 内 `user.username` 改为 `user.name`（两处：`title={user.username}` 与 `{user.username}`）：

```tsx
      {!compact && user ? (
        <span className="max-w-[8rem] truncate text-sm text-muted-foreground" title={user.name}>
          {user.name}
        </span>
      ) : null}
```

- [ ] **Step 6: 修复 `AppLayout.test.tsx`（按需）+ 跑前端测试**

先设置 Node 与运行测试：

```bash
export PATH="/Users/ws.qiu/.nvm/versions/node/v20.20.0/bin:$PATH"
npm --prefix /Users/ws.qiu/GolandProjects/personal/market/frontend run test
```
若 `AppLayout.test.tsx` 里 mock 的 user 用了 `username`，改为 `name`（保持断言文本与新显示一致）。
Expected: 测试 PASS。

- [ ] **Step 7: lint + 构建**

```bash
export PATH="/Users/ws.qiu/.nvm/versions/node/v20.20.0/bin:$PATH"
npm --prefix /Users/ws.qiu/GolandProjects/personal/market/frontend run lint
npm --prefix /Users/ws.qiu/GolandProjects/personal/market/frontend run build
```
Expected: 均无错误。

- [ ] **Step 8: 提交**

```bash
git add frontend/src/lib/auth-api.ts frontend/src/components/auth-context.ts frontend/src/components/auth-provider.tsx frontend/src/pages/LoginPage.tsx frontend/src/layouts/AppLayout.tsx frontend/src/layouts/AppLayout.test.tsx
git commit -m "feat(auth): frontend passphrase login

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

### Task 7: 前端自助改口令

所有角色可在顶栏用户菜单打开"修改口令"弹窗。

**Files:**
- Create: `frontend/src/components/ChangePassphraseDialog.tsx`
- Modify: `frontend/src/layouts/AppLayout.tsx`
- Create: `frontend/src/components/ChangePassphraseDialog.test.tsx`

**Interfaces:**
- Consumes: `changePassphrase(old, new)`（Task 6 的 auth-api）。
- Produces: `<ChangePassphraseDialog open onOpenChange />` 组件；`AppLayout` 顶栏新增触发按钮。

- [ ] **Step 1: 写组件测试（先红）**

`ChangePassphraseDialog.test.tsx`：

```tsx
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { ChangePassphraseDialog } from './ChangePassphraseDialog'
import * as authApi from '@/lib/auth-api'

vi.mock('@/lib/auth-api', () => ({ changePassphrase: vi.fn() }))

describe('ChangePassphraseDialog', () => {
  beforeEach(() => vi.clearAllMocks())

  it('submits old and new passphrase', async () => {
    vi.mocked(authApi.changePassphrase).mockResolvedValueOnce()
    const onOpenChange = vi.fn()
    render(<ChangePassphraseDialog open onOpenChange={onOpenChange} />)

    fireEvent.change(screen.getByLabelText('当前口令'), { target: { value: 'admin12345' } })
    fireEvent.change(screen.getByLabelText('新口令'), { target: { value: 'brand-new' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))

    await waitFor(() =>
      expect(authApi.changePassphrase).toHaveBeenCalledWith('admin12345', 'brand-new'),
    )
  })
})
```

- [ ] **Step 2: 跑测试确认红**

```bash
export PATH="/Users/ws.qiu/.nvm/versions/node/v20.20.0/bin:$PATH"
npm --prefix /Users/ws.qiu/GolandProjects/personal/market/frontend run test -- ChangePassphraseDialog
```
Expected: FAIL（组件不存在）。

- [ ] **Step 3: 写 `ChangePassphraseDialog.tsx`**

复用现有 UI 原子（参考 `LoginPage` 用的 `@/components/ui/*`，弹窗用与项目其它弹窗一致的组件——若项目用 `@/components/ui/dialog` 则用之；若用 `Sheet` 则用 `Sheet`。先 `grep -rl "components/ui/dialog" frontend/src` 确认存在性，存在则用 Dialog，否则退回 Sheet）。以 Dialog 为例：

```tsx
import { useState } from 'react'
import type { FormEvent } from 'react'
import { Loader2 } from 'lucide-react'
import { changePassphrase } from '@/lib/auth-api'
import { getApiErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'

export function ChangePassphraseDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const [oldPassphrase, setOldPassphrase] = useState('')
  const [newPassphrase, setNewPassphrase] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [done, setDone] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    setSubmitting(true)
    try {
      await changePassphrase(oldPassphrase, newPassphrase)
      setDone(true)
      setOldPassphrase('')
      setNewPassphrase('')
    } catch (err) {
      setError(getApiErrorMessage(err))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>修改口令</DialogTitle>
        </DialogHeader>
        <form className="flex flex-col gap-4" onSubmit={handleSubmit}>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="old-passphrase">当前口令</Label>
            <Input
              id="old-passphrase"
              type="password"
              autoComplete="current-password"
              value={oldPassphrase}
              onChange={(e) => setOldPassphrase(e.target.value)}
              required
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="new-passphrase">新口令</Label>
            <Input
              id="new-passphrase"
              type="password"
              autoComplete="new-password"
              value={newPassphrase}
              onChange={(e) => setNewPassphrase(e.target.value)}
              required
            />
          </div>
          {error ? <p className="text-sm text-destructive">{error}</p> : null}
          {done ? <p className="text-sm text-emerald-600">口令已更新</p> : null}
          <Button type="submit" disabled={submitting} className="mt-1">
            {submitting ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : null}
            保存
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}
```

> 若项目没有 `@/components/ui/dialog`，改用现有弹窗组件（`grep -rn "DialogContent\|SheetContent" frontend/src/components/ui` 确认），保持 `<Label>` 文案 `当前口令`/`新口令` 与按钮名 `保存` 不变（测试依赖这些可访问名）。

- [ ] **Step 4: 在 `AppLayout.tsx` 顶栏接入触发按钮**

在 `UserMenu` 里加一个"修改口令"图标按钮（用 `lucide-react` 的 `KeyRound`），点击打开弹窗：

```tsx
import { KeyRound } from 'lucide-react'
import { useState } from 'react'
import { ChangePassphraseDialog } from '@/components/ChangePassphraseDialog'
```
在 `UserMenu` 组件内：
```tsx
  const [pwOpen, setPwOpen] = useState(false)
```
在退出按钮前插入：
```tsx
      <button
        type="button"
        onClick={() => setPwOpen(true)}
        className="inline-flex h-9 w-9 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-accent-foreground"
        aria-label="修改口令"
        title="修改口令"
      >
        <KeyRound className="h-4 w-4" />
      </button>
      <ChangePassphraseDialog open={pwOpen} onOpenChange={setPwOpen} />
```
（`UserMenu` 已是函数组件，可直接加 `useState`；确保 `useState` 已 import。）

- [ ] **Step 5: 跑测试 + lint + 构建**

```bash
export PATH="/Users/ws.qiu/.nvm/versions/node/v20.20.0/bin:$PATH"
npm --prefix /Users/ws.qiu/GolandProjects/personal/market/frontend run test -- ChangePassphraseDialog
npm --prefix /Users/ws.qiu/GolandProjects/personal/market/frontend run lint
npm --prefix /Users/ws.qiu/GolandProjects/personal/market/frontend run build
```
Expected: 全绿。

- [ ] **Step 6: 提交**

```bash
git add frontend/src/components/ChangePassphraseDialog.tsx frontend/src/components/ChangePassphraseDialog.test.tsx frontend/src/layouts/AppLayout.tsx
git commit -m "feat(auth): self-service change passphrase dialog

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

### Task 8: 前端账号管理页（仅 admin）

admin 可在新页面列出/新建/改名改角色改口令/删除账号；导航入口仅对 admin 可见。

**Files:**
- Create: `frontend/src/lib/accounts-api.ts`
- Create: `frontend/src/pages/AccountsPage.tsx`
- Create: `frontend/src/pages/AccountsPage.test.tsx`
- Modify: `frontend/src/router.tsx`
- Modify: `frontend/src/layouts/AppLayout.tsx`

**Interfaces:**
- Consumes: `useAuth().user.role`（控制入口可见）。
- Produces:
  - `accounts-api.ts`：`Account = {id,name,role}`；`listAccounts()`、`createAccount({name,role,passphrase})`、`updateAccount(id,{name?,role?,passphrase?})`、`deleteAccount(id)`。
  - 路由 `/accounts` → `AccountsPage`。
  - 导航项"账号管理"仅 `role==='admin'` 时渲染。

- [ ] **Step 1: 写 `accounts-api.ts`**

```ts
import { createClient } from './http'

export type Account = {
  id: string
  name: string
  role: string
}

export type CreateAccountBody = {
  name: string
  role: string
  passphrase: string
}

export type UpdateAccountBody = {
  name?: string
  role?: string
  passphrase?: string
}

const client = createClient(15_000)

export async function listAccounts(): Promise<Account[]> {
  return (await client.get<{ accounts: Account[] }>('/accounts')).data.accounts
}

export async function createAccount(body: CreateAccountBody): Promise<Account> {
  return (await client.post<Account>('/accounts', body)).data
}

export async function updateAccount(id: string, body: UpdateAccountBody): Promise<void> {
  await client.patch(`/accounts/${id}`, body)
}

export async function deleteAccount(id: string): Promise<void> {
  await client.delete(`/accounts/${id}`)
}
```

> 确认 `createClient` 返回的 axios 实例支持 `.patch`（axios 默认支持）。若项目封装的 client 仅暴露部分方法，先 `grep -n "patch\|delete" frontend/src/lib/http.ts` 确认；缺失则在 client 上补 `patch`/`delete` 透传。

- [ ] **Step 2: 写页面测试（先红）**

`AccountsPage.test.tsx`：

```tsx
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { AccountsPage } from './AccountsPage'
import * as api from '@/lib/accounts-api'

vi.mock('@/lib/accounts-api')

describe('AccountsPage', () => {
  beforeEach(() => vi.clearAllMocks())

  it('lists accounts and creates a new one', async () => {
    vi.mocked(api.listAccounts).mockResolvedValue([
      { id: 'a1', name: '管理员', role: 'admin' },
    ])
    vi.mocked(api.createAccount).mockResolvedValue({ id: 'u1', name: '老王', role: 'user' })

    render(<AccountsPage />)
    await waitFor(() => expect(screen.getByText('管理员')).toBeInTheDocument())

    fireEvent.change(screen.getByLabelText('名字'), { target: { value: '老王' } })
    fireEvent.change(screen.getByLabelText('口令'), { target: { value: 'secret-1' } })
    fireEvent.click(screen.getByRole('button', { name: '创建账号' }))

    await waitFor(() =>
      expect(api.createAccount).toHaveBeenCalledWith({ name: '老王', role: 'user', passphrase: 'secret-1' }),
    )
  })
})
```

- [ ] **Step 3: 跑测试确认红**

```bash
export PATH="/Users/ws.qiu/.nvm/versions/node/v20.20.0/bin:$PATH"
npm --prefix /Users/ws.qiu/GolandProjects/personal/market/frontend run test -- AccountsPage
```
Expected: FAIL（页面不存在）。

- [ ] **Step 4: 写 `AccountsPage.tsx`**

最小可用：列表 + 新建表单（名字/角色/口令）+ 每行删除与重置口令按钮。删除/重置用浏览器 `confirm`/`prompt` 保持精简（与项目其它页风格一致即可；若项目已有确认弹窗组件则复用）。

```tsx
import { useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import {
  listAccounts,
  createAccount,
  updateAccount,
  deleteAccount,
} from '@/lib/accounts-api'
import type { Account } from '@/lib/accounts-api'
import { getApiErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'

export function AccountsPage() {
  const [accounts, setAccounts] = useState<Account[]>([])
  const [name, setName] = useState('')
  const [role, setRole] = useState('user')
  const [passphrase, setPassphrase] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function reload() {
    try {
      setAccounts(await listAccounts())
    } catch (err) {
      setError(getApiErrorMessage(err))
    }
  }

  useEffect(() => {
    void reload()
  }, [])

  async function handleCreate(e: FormEvent) {
    e.preventDefault()
    setError(null)
    setBusy(true)
    try {
      await createAccount({ name, role, passphrase })
      setName('')
      setPassphrase('')
      setRole('user')
      await reload()
    } catch (err) {
      setError(getApiErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  async function handleDelete(id: string) {
    if (!window.confirm('确定删除该账号？名下数据将一并删除。')) return
    try {
      await deleteAccount(id)
      await reload()
    } catch (err) {
      setError(getApiErrorMessage(err))
    }
  }

  async function handleResetPassphrase(id: string) {
    const next = window.prompt('输入新口令（至少 6 位）')
    if (!next) return
    try {
      await updateAccount(id, { passphrase: next })
      window.alert('口令已重置')
    } catch (err) {
      setError(getApiErrorMessage(err))
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-lg font-semibold">账号管理</h1>
      {error ? <p className="text-sm text-destructive">{error}</p> : null}

      <Card>
        <CardHeader>
          <CardTitle className="text-base">新建账号</CardTitle>
        </CardHeader>
        <CardContent>
          <form className="flex flex-col gap-4 sm:flex-row sm:items-end" onSubmit={handleCreate}>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="acc-name">名字</Label>
              <Input id="acc-name" value={name} onChange={(e) => setName(e.target.value)} required />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="acc-role">角色</Label>
              <select
                id="acc-role"
                value={role}
                onChange={(e) => setRole(e.target.value)}
                className="h-9 rounded-md border border-input bg-background px-3 text-sm"
              >
                <option value="user">普通用户</option>
                <option value="admin">管理员</option>
              </select>
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="acc-passphrase">口令</Label>
              <Input
                id="acc-passphrase"
                type="password"
                autoComplete="new-password"
                value={passphrase}
                onChange={(e) => setPassphrase(e.target.value)}
                required
              />
            </div>
            <Button type="submit" disabled={busy}>
              创建账号
            </Button>
          </form>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">已有账号</CardTitle>
        </CardHeader>
        <CardContent>
          <ul className="flex flex-col divide-y divide-border">
            {accounts.map((a) => (
              <li key={a.id} className="flex items-center justify-between gap-2 py-2">
                <span className="text-sm">
                  {a.name}
                  <span className="ml-2 text-xs text-muted-foreground">
                    {a.role === 'admin' ? '管理员' : '普通用户'}
                  </span>
                </span>
                <span className="flex gap-2">
                  <Button type="button" variant="outline" onClick={() => void handleResetPassphrase(a.id)}>
                    重置口令
                  </Button>
                  <Button type="button" variant="destructive" onClick={() => void handleDelete(a.id)}>
                    删除
                  </Button>
                </span>
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>
    </div>
  )
}
```

> `Button` 的 `variant="outline"/"destructive"` 需与项目 `ui/button` 暴露的变体一致；先 `grep -n "variant" frontend/src/components/ui/button.tsx` 核对，不一致则改用存在的变体名。

- [ ] **Step 5: 跑页面测试确认通过**

```bash
export PATH="/Users/ws.qiu/.nvm/versions/node/v20.20.0/bin:$PATH"
npm --prefix /Users/ws.qiu/GolandProjects/personal/market/frontend run test -- AccountsPage
```
Expected: PASS。

- [ ] **Step 6: 挂路由 `router.tsx`**

在文件顶部加 import：
```tsx
import { AccountsPage } from '@/pages/AccountsPage'
```
在 `children` 数组里（`settings` 路由附近）加：
```tsx
      { path: 'accounts', element: <AccountsPage /> },
```

- [ ] **Step 7: 导航入口仅 admin 可见（`AppLayout.tsx`）**

`navItems` 是静态数组，需根据角色过滤。把 `NavList` 改为读取角色：

在 `AppLayout.tsx` 顶部 import 加 `Users` 图标与 `useAuth`（`useAuth` 可能已通过 `UserMenu` 引入，确保 `NavList` 也能拿到）：
```tsx
import { Users } from 'lucide-react'
import { useAuth } from '@/components/auth-context'
```
把 `NavList` 改为：
```tsx
function NavList({ onNavigate }: { onNavigate?: () => void }) {
  const { user } = useAuth()
  const items = [
    ...navItems,
    ...(user?.role === 'admin' ? [{ to: '/accounts', label: '账号管理', icon: Users }] : []),
  ]
  return (
    <nav className="flex flex-col gap-1">
      {items.map((item) => (
        <NavLink
          key={item.to}
          to={item.to}
          end={item.to === '/'}
          onClick={onNavigate}
          className={({ isActive }) =>
            cn(
              'flex items-center gap-2 rounded-md px-3 py-2 text-sm transition-colors',
              isActive ? 'bg-primary text-primary-foreground' : 'text-foreground/70 hover:bg-accent hover:text-accent-foreground',
            )
          }
        >
          <item.icon className="h-4 w-4" />
          {item.label}
        </NavLink>
      ))}
    </nav>
  )
}
```

- [ ] **Step 8: 全量前端测试 + lint + 构建**

```bash
export PATH="/Users/ws.qiu/.nvm/versions/node/v20.20.0/bin:$PATH"
npm --prefix /Users/ws.qiu/GolandProjects/personal/market/frontend run test
npm --prefix /Users/ws.qiu/GolandProjects/personal/market/frontend run lint
npm --prefix /Users/ws.qiu/GolandProjects/personal/market/frontend run build
```
Expected: 全绿。若 `AppLayout` 既有测试因新增 admin 入口或 `useAuth` 依赖而失败，确保测试在 `AuthProvider`/mock 下渲染并补齐角色 mock。

- [ ] **Step 9: 提交**

```bash
git add frontend/src/lib/accounts-api.ts frontend/src/pages/AccountsPage.tsx frontend/src/pages/AccountsPage.test.tsx frontend/src/router.tsx frontend/src/layouts/AppLayout.tsx
git commit -m "feat(auth): admin account management page

Co-Authored-By: Claude Opus 4.8 <noreply@anthropic.com>"
```

---

## 端到端联调（手动验证，非强制任务）

后端 `go run main.go`（8000），前端 dev（5173），按 README/start.sh。验证：
1. 用 `admin12345` 登录 → 进入后台、顶栏显示"管理员"、可见"账号管理"。
2. 账号管理新建一个 user（名字+口令）→ 列表出现。
3. 退出，用新 user 口令登录 → 看不到"账号管理"入口。
4. 用户菜单"修改口令"改口令 → 退出用新口令登录成功。
5. admin 删除该 user → 列表消失。
6. 删除最后一个 admin / 把唯一 admin 降级 → 报错"不能删除或降级最后一个管理员"。

## Self-Review（plan 作者已核对）

- **Spec 覆盖**：身份模型（口令=账号，name 辨识）→ T1/T2；保留 admin 数据 + admin12345 一次性 → T3 引导；登录/会话不变 → T3；账号 CRUD + 最后 admin 护栏 → T4/T5；自助改口令 → T3(后端)+T7(前端)；口令全局唯一 → T3/T4；前端登录单口令框 → T6；账号管理页仅 admin → T8；级联删除 → T2/T4。
- **占位符**：无 TBD/TODO；每个代码步给出完整代码。
- **类型一致**：`Login(passphrase)`、`ChangePassphrase`、`CreateAccountInput/UpdateAccountInput`、`accountResponse{account,token}`、前端 `AuthUser.name` 在各任务间一致。
