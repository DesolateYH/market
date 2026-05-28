# Phase 0: Foundation (Persistence + Settings Center) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the no-persistence/localStorage-only model with a SQLite-backed settings center, and re-platform the React frontend on react-router + zustand + TanStack Query + shadcn/ui — keeping the existing `POST /api/portfolio/analyze` route and all current tests green.

**Architecture:**
- Backend: add `infrastructure/db` (sqlx + modernc.org/sqlite + embed migrations) and a key-value `app_setting` table. New `SettingsRepository` → `SettingsService` → `/api/settings` HTTP endpoints. Existing `PortfolioService` untouched. `main.go` opens DB on startup, runs migrations, wires the new service, closes DB on shutdown.
- Frontend: introduce `react-router-dom` with two routes — `/` (existing quick-analyze workbench, refactored to read config from backend) and `/settings` (new page using shadcn/ui + react-hook-form against `/api/settings`). TanStack Query owns all server state. zustand reserved for later UI state.

**Tech Stack:** Go 1.25, sqlx, modernc.org/sqlite, embed; React 19, react-router-dom 6, @tanstack/react-query 5, zustand 4, react-hook-form 7, zod 3, shadcn/ui, Tailwind 3, vitest.

---

## File Structure

### Backend — new files

| Path | Responsibility |
|------|----------------|
| `backend/internal/infrastructure/db/sqlite.go` | Open `*sqlx.DB` with WAL+foreign_keys; close helper |
| `backend/internal/infrastructure/db/sqlite_test.go` | Verifies open `:memory:` succeeds, pragmas applied |
| `backend/internal/infrastructure/db/migrator.go` | Embed `migrations/*.sql`, run unapplied in version order inside a transaction |
| `backend/internal/infrastructure/db/migrator_test.go` | Verify idempotent migration, schema_migration ledger |
| `backend/internal/infrastructure/db/migrations/001_init.sql` | `schema_migration` + `app_setting` |
| `backend/internal/infrastructure/repository/settings_repo.go` | `Get(key) → (raw, exists)`, `Set(key, raw)`, `GetAll() → map` |
| `backend/internal/infrastructure/repository/settings_repo_test.go` | Round-trip, upsert, get-all, get-missing |
| `backend/internal/application/settings_service.go` | Typed getters/setters for `ai_config` and `source_config`; mask on read |
| `backend/internal/application/settings_service_test.go` | Mask behavior, partial updates, defaults when unset |
| `backend/internal/interfaces/http/handlers_settings.go` | `GET /api/settings`, `PUT /api/settings` |
| `backend/internal/interfaces/http/handlers_settings_test.go` | HTTP-layer black box |

### Backend — modified files

| Path | Change |
|------|--------|
| `backend/go.mod` | Add `modernc.org/sqlite`, `github.com/jmoiron/sqlx` |
| `backend/internal/interfaces/http/router.go` | Extend `RouterArgs` with `SettingsUseCase`; mount `/api/settings` |
| `backend/main.go` | Open DB, run migrations, build SettingsService, inject into router, close DB on shutdown |

### Frontend — new files

| Path | Responsibility |
|------|----------------|
| `frontend/src/lib/utils.ts` | shadcn `cn` helper |
| `frontend/src/lib/query-client.ts` | Single QueryClient instance |
| `frontend/src/lib/settings-api.ts` | Typed GET/PUT against `/api/settings` |
| `frontend/src/lib/settings-api.test.ts` | mocks axios, asserts request shape and mask handling |
| `frontend/src/components/ui/button.tsx` | shadcn |
| `frontend/src/components/ui/input.tsx` | shadcn |
| `frontend/src/components/ui/label.tsx` | shadcn |
| `frontend/src/components/ui/card.tsx` | shadcn |
| `frontend/src/layouts/AppLayout.tsx` | Sidebar nav + content outlet |
| `frontend/src/pages/SettingsPage.tsx` | Form (react-hook-form + zod) to read/write settings |
| `frontend/src/pages/SettingsPage.test.tsx` | Smoke: renders, submits |
| `frontend/src/pages/QuickAnalyzePage.tsx` | Body of current App.tsx, refactored to fetch config from backend |
| `frontend/src/router.tsx` | `createBrowserRouter` config |
| `frontend/components.json` | shadcn config |

### Frontend — modified files

| Path | Change |
|------|--------|
| `frontend/package.json` | Add `react-router-dom`, `zustand`, `@tanstack/react-query`, `react-hook-form`, `zod`, `@hookform/resolvers`, `clsx`/`tailwind-merge` (already present), shadcn deps |
| `frontend/src/main.tsx` | Wrap in `QueryClientProvider` + mount router |
| `frontend/src/App.tsx` | Becomes a thin shell exporting the router root (or removed; `main.tsx` imports router directly) |
| `frontend/src/index.css` | shadcn base CSS variables under `:root` and `.dark` |
| `frontend/tailwind.config.js` | shadcn theme extension + content paths |
| `frontend/tsconfig.app.json` | Add `paths: { "@/*": ["src/*"] }` |
| `frontend/tsconfig.json` (top-level) | Same path alias for editor support |
| `frontend/vite.config.ts` | Resolve `@/` alias |

### Out of scope for Phase 0

- Multi-portfolio CRUD, watchlists, analysis history — Phase 1
- Migrating `lib/config.ts` (kept untouched; QuickAnalyzePage just stops calling its `loadSavedConfig`/`saveConfig`. Dead code removal deferred to Phase 1.)
- Updating `ConfigPanel.tsx` and `SourceConfigPanel.tsx` (kept in the codebase; SettingsPage owns its own form. They become unused; removal deferred.)
- Frontend Zustand stores — install only; no stores created yet.

---

## Task 1: Backend — SQLite connection package

**Files:**
- Modify: `backend/go.mod`
- Create: `backend/internal/infrastructure/db/sqlite.go`
- Create: `backend/internal/infrastructure/db/sqlite_test.go`

- [ ] **Step 1: Add deps**

```bash
cd backend && go get modernc.org/sqlite@latest github.com/jmoiron/sqlx@latest && go mod tidy
```

Expected: `go.mod` adds `modernc.org/sqlite` and `github.com/jmoiron/sqlx` in the require block, no errors.

- [ ] **Step 2: Write failing test for `db.Open`**

Create `backend/internal/infrastructure/db/sqlite_test.go`:

```go
package db

import (
	"testing"
)

func TestOpenInMemory(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	if err := conn.Ping(); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	var fk int
	if err := conn.Get(&fk, "PRAGMA foreign_keys"); err != nil {
		t.Fatalf("PRAGMA foreign_keys: %v", err)
	}
	if fk != 1 {
		t.Fatalf("expected foreign_keys=1, got %d", fk)
	}
}

func TestOpenFileCreatesParentDir(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/nested/app.db"
	conn, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	conn.Close()
}
```

- [ ] **Step 3: Run test to confirm it fails**

```bash
cd backend && go test ./internal/infrastructure/db/ -run TestOpen -v
```

Expected: FAIL with "undefined: Open".

- [ ] **Step 4: Implement `sqlite.go`**

Create `backend/internal/infrastructure/db/sqlite.go`:

```go
package db

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

const driverName = "sqlite"

// Open returns a *sqlx.DB backed by modernc.org/sqlite with WAL, foreign keys,
// and a 5s busy timeout. Pass ":memory:" for ephemeral connections in tests.
func Open(path string) (*sqlx.DB, error) {
	if path == "" {
		return nil, fmt.Errorf("db: path is required")
	}
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("db: create parent dir: %w", err)
		}
	}

	dsn := path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	conn, err := sqlx.Open(driverName, dsn)
	if err != nil {
		return nil, fmt.Errorf("db: open: %w", err)
	}
	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	conn.SetMaxOpenConns(1) // SQLite: single writer
	return conn, nil
}
```

- [ ] **Step 5: Run tests to confirm pass**

```bash
cd backend && go test ./internal/infrastructure/db/ -v
```

Expected: PASS for both tests.

- [ ] **Step 6: Commit**

```bash
git add backend/go.mod backend/go.sum backend/internal/infrastructure/db/sqlite.go backend/internal/infrastructure/db/sqlite_test.go
git commit -m "Add SQLite connection helper (Phase 0)"
```

---

## Task 2: Backend — Migration runner + initial schema

**Files:**
- Create: `backend/internal/infrastructure/db/migrator.go`
- Create: `backend/internal/infrastructure/db/migrator_test.go`
- Create: `backend/internal/infrastructure/db/migrations/001_init.sql`

- [ ] **Step 1: Write the initial migration**

Create `backend/internal/infrastructure/db/migrations/001_init.sql`:

```sql
CREATE TABLE IF NOT EXISTS schema_migration (
  version TEXT PRIMARY KEY,
  applied_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS app_setting (
  key TEXT PRIMARY KEY,
  value_json TEXT NOT NULL,
  updated_at INTEGER NOT NULL
);
```

- [ ] **Step 2: Write failing test for migrator**

Create `backend/internal/infrastructure/db/migrator_test.go`:

```go
package db

import (
	"context"
	"testing"
)

func TestMigrateAppliesPendingThenIdempotent(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	ctx := context.Background()
	if err := Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate first call: %v", err)
	}

	var count int
	if err := conn.GetContext(ctx, &count, "SELECT COUNT(*) FROM schema_migration"); err != nil {
		t.Fatalf("count schema_migration: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 migration applied, got %d", count)
	}

	// Idempotent second run.
	if err := Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate second call: %v", err)
	}
	if err := conn.GetContext(ctx, &count, "SELECT COUNT(*) FROM schema_migration"); err != nil {
		t.Fatalf("count after rerun: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 migration after rerun, got %d", count)
	}

	// app_setting exists.
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO app_setting (key, value_json, updated_at) VALUES (?, ?, ?)`,
		"x", `{"v":1}`, 0,
	); err != nil {
		t.Fatalf("insert app_setting: %v", err)
	}
}
```

- [ ] **Step 3: Run test to confirm it fails**

```bash
cd backend && go test ./internal/infrastructure/db/ -run TestMigrate -v
```

Expected: FAIL with "undefined: Migrate".

- [ ] **Step 4: Implement migrator**

Create `backend/internal/infrastructure/db/migrator.go`:

```go
package db

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Migrate applies all *.sql files in migrations/ that haven't been recorded in
// schema_migration. File ordering is by lexical filename (use NNN_ prefixes).
// Each migration runs inside its own transaction together with the ledger insert.
func Migrate(ctx context.Context, db *sqlx.DB) error {
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migration (
		  version TEXT PRIMARY KEY,
		  applied_at INTEGER NOT NULL
		)
	`); err != nil {
		return fmt.Errorf("migrate: create ledger: %w", err)
	}

	applied := map[string]struct{}{}
	rows, err := db.QueryxContext(ctx, "SELECT version FROM schema_migration")
	if err != nil {
		return fmt.Errorf("migrate: read ledger: %w", err)
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return fmt.Errorf("migrate: scan ledger: %w", err)
		}
		applied[v] = struct{}{}
	}
	rows.Close()

	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("migrate: read embed: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)

	for _, name := range names {
		version := strings.TrimSuffix(name, ".sql")
		if _, ok := applied[version]; ok {
			continue
		}
		body, err := fs.ReadFile(migrationsFS, "migrations/"+name)
		if err != nil {
			return fmt.Errorf("migrate %s: read: %w", name, err)
		}
		if err := applyOne(ctx, db, version, string(body)); err != nil {
			return err
		}
	}
	return nil
}

func applyOne(ctx context.Context, db *sqlx.DB, version, body string) error {
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("migrate %s: begin: %w", version, err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, body); err != nil {
		return fmt.Errorf("migrate %s: exec: %w", version, err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migration (version, applied_at) VALUES (?, ?)`,
		version, time.Now().Unix(),
	); err != nil {
		return fmt.Errorf("migrate %s: record: %w", version, err)
	}
	return tx.Commit()
}
```

- [ ] **Step 5: Run test to confirm pass**

```bash
cd backend && go test ./internal/infrastructure/db/ -v
```

Expected: All db tests PASS.

- [ ] **Step 6: Commit**

```bash
git add backend/internal/infrastructure/db/
git commit -m "Add embed-based SQLite migration runner with 001_init schema"
```

---

## Task 3: Backend — Settings repository

**Files:**
- Create: `backend/internal/infrastructure/repository/settings_repo.go`
- Create: `backend/internal/infrastructure/repository/settings_repo_test.go`

- [ ] **Step 1: Write failing test**

Create `backend/internal/infrastructure/repository/settings_repo_test.go`:

```go
package repository

import (
	"context"
	"encoding/json"
	"testing"

	"market-backend/internal/infrastructure/db"
)

func newRepoForTest(t *testing.T) *SettingsRepository {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewSettingsRepository(conn)
}

func TestSettingsRepository_GetMissing(t *testing.T) {
	repo := newRepoForTest(t)
	raw, ok, err := repo.Get(context.Background(), "ai_config")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if ok {
		t.Fatalf("expected ok=false for missing key, got value=%s", string(raw))
	}
}

func TestSettingsRepository_SetThenGet(t *testing.T) {
	repo := newRepoForTest(t)
	ctx := context.Background()
	body := json.RawMessage(`{"base_url":"https://api.openai.com/v1","api_key":"k","model_name":"gpt-4o","tushare_token":""}`)
	if err := repo.Set(ctx, "ai_config", body); err != nil {
		t.Fatalf("Set: %v", err)
	}
	raw, ok, err := repo.Get(ctx, "ai_config")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !ok {
		t.Fatal("expected ok=true after Set")
	}
	if string(raw) != string(body) {
		t.Fatalf("round-trip mismatch: got %s", string(raw))
	}
}

func TestSettingsRepository_SetUpserts(t *testing.T) {
	repo := newRepoForTest(t)
	ctx := context.Background()
	if err := repo.Set(ctx, "k", json.RawMessage(`{"v":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := repo.Set(ctx, "k", json.RawMessage(`{"v":2}`)); err != nil {
		t.Fatal(err)
	}
	raw, _, _ := repo.Get(ctx, "k")
	if string(raw) != `{"v":2}` {
		t.Fatalf("expected upserted value, got %s", string(raw))
	}
}

func TestSettingsRepository_GetAll(t *testing.T) {
	repo := newRepoForTest(t)
	ctx := context.Background()
	_ = repo.Set(ctx, "a", json.RawMessage(`1`))
	_ = repo.Set(ctx, "b", json.RawMessage(`"x"`))
	all, err := repo.GetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(all))
	}
	if string(all["a"]) != "1" || string(all["b"]) != `"x"` {
		t.Fatalf("bad payloads: %v", all)
	}
}
```

- [ ] **Step 2: Run test to confirm it fails**

```bash
cd backend && go test ./internal/infrastructure/repository/ -v
```

Expected: FAIL with "no Go files" or undefined symbols.

- [ ] **Step 3: Implement repository**

Create `backend/internal/infrastructure/repository/settings_repo.go`:

```go
package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"database/sql"

	"github.com/jmoiron/sqlx"
)

type SettingsRepository struct {
	db *sqlx.DB
}

func NewSettingsRepository(conn *sqlx.DB) *SettingsRepository {
	return &SettingsRepository{db: conn}
}

// Get returns the stored JSON for key. ok=false means no row.
func (r *SettingsRepository) Get(ctx context.Context, key string) (json.RawMessage, bool, error) {
	var raw string
	err := r.db.GetContext(ctx, &raw, `SELECT value_json FROM app_setting WHERE key = ?`, key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("settings get: %w", err)
	}
	return json.RawMessage(raw), true, nil
}

// Set upserts the JSON for key.
func (r *SettingsRepository) Set(ctx context.Context, key string, value json.RawMessage) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO app_setting (key, value_json, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at
	`, key, string(value), time.Now().Unix())
	if err != nil {
		return fmt.Errorf("settings set %s: %w", key, err)
	}
	return nil
}

// GetAll returns every setting keyed by name.
func (r *SettingsRepository) GetAll(ctx context.Context) (map[string]json.RawMessage, error) {
	type row struct {
		Key   string `db:"key"`
		Value string `db:"value_json"`
	}
	var rows []row
	if err := r.db.SelectContext(ctx, &rows, `SELECT key, value_json FROM app_setting`); err != nil {
		return nil, fmt.Errorf("settings get all: %w", err)
	}
	out := make(map[string]json.RawMessage, len(rows))
	for _, r := range rows {
		out[r.Key] = json.RawMessage(r.Value)
	}
	return out, nil
}
```

- [ ] **Step 4: Run test to confirm pass**

```bash
cd backend && go test ./internal/infrastructure/repository/ -v
```

Expected: All 4 tests PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/infrastructure/repository/
git commit -m "Add SettingsRepository (key-value JSON store)"
```

---

## Task 4: Backend — Settings service with masking

**Files:**
- Create: `backend/internal/application/settings_service.go`
- Create: `backend/internal/application/settings_service_test.go`

The service exposes typed reads/writes for `ai_config` and `source_config`. Secrets (`api_key`, `tushare_token`) are masked on `View`. Setters accept partial updates: empty string for a secret means "leave existing value untouched".

- [ ] **Step 1: Write failing test**

Create `backend/internal/application/settings_service_test.go`:

```go
package application

import (
	"context"
	"encoding/json"
	"testing"

	"market-backend/internal/domain"
)

type fakeSettingsRepo struct {
	store map[string]json.RawMessage
}

func newFakeRepo() *fakeSettingsRepo { return &fakeSettingsRepo{store: map[string]json.RawMessage{}} }

func (f *fakeSettingsRepo) Get(_ context.Context, key string) (json.RawMessage, bool, error) {
	v, ok := f.store[key]
	return v, ok, nil
}
func (f *fakeSettingsRepo) Set(_ context.Context, key string, v json.RawMessage) error {
	f.store[key] = v
	return nil
}
func (f *fakeSettingsRepo) GetAll(_ context.Context) (map[string]json.RawMessage, error) {
	out := make(map[string]json.RawMessage, len(f.store))
	for k, v := range f.store {
		out[k] = v
	}
	return out, nil
}

func TestSettingsService_ViewReturnsDefaultsWhenEmpty(t *testing.T) {
	svc := NewSettingsService(newFakeRepo())
	view, err := svc.View(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if view.AIConfig.BaseURL == "" {
		t.Fatal("expected default base_url")
	}
	if view.AIConfig.APIKeySet {
		t.Fatal("expected api_key not set when unconfigured")
	}
	if !view.SourceConfig.MarketQuotesEnabled {
		t.Fatal("expected market_quotes_enabled=true by default")
	}
}

func TestSettingsService_UpdateAIConfigPersistsAndMasksOnRead(t *testing.T) {
	repo := newFakeRepo()
	svc := NewSettingsService(repo)
	ctx := context.Background()

	err := svc.UpdateAIConfig(ctx, AIConfigUpdate{
		BaseURL:      strPtr("https://api.example.com/v1"),
		APIKey:       strPtr("secret-key"),
		ModelName:    strPtr("gpt-4o-mini"),
		TushareToken: strPtr("ts-token"),
	})
	if err != nil {
		t.Fatalf("UpdateAIConfig: %v", err)
	}

	cfg, err := svc.GetAIConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIKey != "secret-key" || cfg.TushareToken != "ts-token" {
		t.Fatalf("expected raw secrets in GetAIConfig, got %+v", cfg)
	}

	view, _ := svc.View(ctx)
	if view.AIConfig.APIKey != "" || view.AIConfig.TushareToken != "" {
		t.Fatalf("expected masked secrets in View, got %+v", view.AIConfig)
	}
	if !view.AIConfig.APIKeySet || !view.AIConfig.TushareTokenSet {
		t.Fatalf("expected *Set flags true, got %+v", view.AIConfig)
	}
	if view.AIConfig.BaseURL != "https://api.example.com/v1" {
		t.Fatalf("non-secret should be visible, got %q", view.AIConfig.BaseURL)
	}
}

func TestSettingsService_PartialUpdatePreservesUnsetSecrets(t *testing.T) {
	repo := newFakeRepo()
	svc := NewSettingsService(repo)
	ctx := context.Background()

	_ = svc.UpdateAIConfig(ctx, AIConfigUpdate{
		BaseURL: strPtr("https://api.example.com/v1"),
		APIKey:  strPtr("original-key"),
	})

	err := svc.UpdateAIConfig(ctx, AIConfigUpdate{
		ModelName: strPtr("gpt-4o-mini"),
	})
	if err != nil {
		t.Fatalf("partial update: %v", err)
	}

	cfg, _ := svc.GetAIConfig(ctx)
	if cfg.APIKey != "original-key" {
		t.Fatalf("expected api_key preserved, got %q", cfg.APIKey)
	}
	if cfg.ModelName != "gpt-4o-mini" {
		t.Fatalf("expected model_name updated, got %q", cfg.ModelName)
	}
}

func TestSettingsService_UpdateSourceConfigReplaces(t *testing.T) {
	repo := newFakeRepo()
	svc := NewSettingsService(repo)
	ctx := context.Background()

	err := svc.UpdateSourceConfig(ctx, domain.SourceConfig{
		MarketQuotesEnabled: false,
		InformationSources: []domain.InformationSource{
			{ID: "x", Name: "x", Type: domain.SourceTypeWebURL, Enabled: true, URL: "https://example.com", Priority: 1, MaxItems: 1, TimeoutSeconds: 5},
		},
	})
	if err != nil {
		t.Fatalf("UpdateSourceConfig: %v", err)
	}
	cfg, err := svc.GetSourceConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MarketQuotesEnabled {
		t.Fatal("expected market_quotes_enabled=false")
	}
	if len(cfg.InformationSources) != 1 || cfg.InformationSources[0].ID != "x" {
		t.Fatalf("expected single source ID=x, got %+v", cfg.InformationSources)
	}
}

func strPtr(s string) *string { return &s }
```

The test references `domain.SourceTypeWebURL` and `domain.InformationSource`. Verify the exact constant name in `backend/internal/domain/source.go`:

```bash
grep -n "InformationSourceType" backend/internal/domain/source.go | head -5
```

If the existing constant is named differently (e.g. `WebURL` or `SourceWebURL`), rename `domain.SourceTypeWebURL` in the test accordingly.

- [ ] **Step 2: Run test to confirm it fails**

```bash
cd backend && go test ./internal/application/ -run TestSettingsService -v
```

Expected: FAIL with "undefined: NewSettingsService" etc.

- [ ] **Step 3: Implement service**

Create `backend/internal/application/settings_service.go`:

```go
package application

import (
	"context"
	"encoding/json"
	"fmt"

	"market-backend/internal/domain"
)

const (
	settingKeyAIConfig     = "ai_config"
	settingKeySourceConfig = "source_config"
)

type SettingsRepository interface {
	Get(ctx context.Context, key string) (json.RawMessage, bool, error)
	Set(ctx context.Context, key string, value json.RawMessage) error
	GetAll(ctx context.Context) (map[string]json.RawMessage, error)
}

type SettingsService struct {
	repo SettingsRepository
}

func NewSettingsService(repo SettingsRepository) *SettingsService {
	return &SettingsService{repo: repo}
}

// AIConfigUpdate is a partial update. Nil pointer = "leave existing value untouched".
type AIConfigUpdate struct {
	BaseURL      *string `json:"base_url,omitempty"`
	APIKey       *string `json:"api_key,omitempty"`
	ModelName    *string `json:"model_name,omitempty"`
	TushareToken *string `json:"tushare_token,omitempty"`
}

// AIConfigView is the read-side projection with secrets masked.
type AIConfigView struct {
	BaseURL         string `json:"base_url"`
	APIKey          string `json:"api_key"`           // always ""
	APIKeySet       bool   `json:"api_key_set"`
	ModelName       string `json:"model_name"`
	TushareToken    string `json:"tushare_token"`     // always ""
	TushareTokenSet bool   `json:"tushare_token_set"`
}

type SettingsView struct {
	AIConfig     AIConfigView        `json:"ai_config"`
	SourceConfig domain.SourceConfig `json:"source_config"`
}

func defaultAIConfig() domain.AIConfig {
	return domain.AIConfig{
		BaseURL:   "https://api.openai.com/v1",
		ModelName: "gpt-4o-mini",
	}
}

func (s *SettingsService) GetAIConfig(ctx context.Context) (domain.AIConfig, error) {
	raw, ok, err := s.repo.Get(ctx, settingKeyAIConfig)
	if err != nil {
		return domain.AIConfig{}, err
	}
	if !ok {
		return defaultAIConfig(), nil
	}
	var cfg domain.AIConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return domain.AIConfig{}, fmt.Errorf("settings: unmarshal ai_config: %w", err)
	}
	return cfg, nil
}

func (s *SettingsService) UpdateAIConfig(ctx context.Context, patch AIConfigUpdate) error {
	current, err := s.GetAIConfig(ctx)
	if err != nil {
		return err
	}
	if patch.BaseURL != nil {
		current.BaseURL = *patch.BaseURL
	}
	if patch.APIKey != nil && *patch.APIKey != "" {
		current.APIKey = *patch.APIKey
	}
	if patch.ModelName != nil {
		current.ModelName = *patch.ModelName
	}
	if patch.TushareToken != nil && *patch.TushareToken != "" {
		current.TushareToken = *patch.TushareToken
	}
	raw, err := json.Marshal(current)
	if err != nil {
		return fmt.Errorf("settings: marshal ai_config: %w", err)
	}
	return s.repo.Set(ctx, settingKeyAIConfig, raw)
}

func (s *SettingsService) GetSourceConfig(ctx context.Context) (domain.SourceConfig, error) {
	raw, ok, err := s.repo.Get(ctx, settingKeySourceConfig)
	if err != nil {
		return domain.SourceConfig{}, err
	}
	if !ok {
		return domain.DefaultSourceConfig(), nil
	}
	var cfg domain.SourceConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return domain.SourceConfig{}, fmt.Errorf("settings: unmarshal source_config: %w", err)
	}
	return cfg, nil
}

func (s *SettingsService) UpdateSourceConfig(ctx context.Context, cfg domain.SourceConfig) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("settings: marshal source_config: %w", err)
	}
	return s.repo.Set(ctx, settingKeySourceConfig, raw)
}

func (s *SettingsService) View(ctx context.Context) (SettingsView, error) {
	ai, err := s.GetAIConfig(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	src, err := s.GetSourceConfig(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	return SettingsView{
		AIConfig: AIConfigView{
			BaseURL:         ai.BaseURL,
			ModelName:       ai.ModelName,
			APIKey:          "",
			APIKeySet:       ai.APIKey != "",
			TushareToken:    "",
			TushareTokenSet: ai.TushareToken != "",
		},
		SourceConfig: src,
	}, nil
}
```

If `domain.DefaultSourceConfig()` does not exist with that exact name, run:

```bash
grep -n "func Default" backend/internal/domain/source.go
```

and adjust the call site.

- [ ] **Step 4: Run test to confirm pass**

```bash
cd backend && go test ./internal/application/ -v
```

Expected: All settings_service tests PASS. Existing `portfolio_service_test.go` also PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/application/settings_service.go backend/internal/application/settings_service_test.go
git commit -m "Add SettingsService with secret masking and partial updates"
```

---

## Task 5: Backend — HTTP handlers + router wiring

**Files:**
- Create: `backend/internal/interfaces/http/handlers_settings.go`
- Create: `backend/internal/interfaces/http/handlers_settings_test.go`
- Modify: `backend/internal/interfaces/http/router.go`

- [ ] **Step 1: Write failing handler test**

Create `backend/internal/interfaces/http/handlers_settings_test.go`:

```go
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

type fakeSettings struct {
	view    application.SettingsView
	lastAIUpdate     *application.AIConfigUpdate
	lastSourceUpdate *domain.SourceConfig
}

func (f *fakeSettings) View(_ context.Context) (application.SettingsView, error) {
	return f.view, nil
}
func (f *fakeSettings) UpdateAIConfig(_ context.Context, patch application.AIConfigUpdate) error {
	f.lastAIUpdate = &patch
	return nil
}
func (f *fakeSettings) UpdateSourceConfig(_ context.Context, cfg domain.SourceConfig) error {
	f.lastSourceUpdate = &cfg
	return nil
}

func newRouterWithSettings(t *testing.T, fake *fakeSettings) http.Handler {
	t.Helper()
	return NewRouter(RouterArgs{
		PortfolioUseCase: stubPortfolioUseCase{},
		SettingsUseCase:  fake,
		AllowedOrigins:   []string{"*"},
	})
}

type stubPortfolioUseCase struct{}

func (stubPortfolioUseCase) GetQuote(context.Context, string, string) (domain.AssetQuote, error) {
	return domain.AssetQuote{}, nil
}
func (stubPortfolioUseCase) AnalyzePortfolio(context.Context, application.AnalyzePortfolioCommand) (domain.PortfolioAnalysis, error) {
	return domain.PortfolioAnalysis{}, nil
}

func TestGetSettingsReturnsView(t *testing.T) {
	fake := &fakeSettings{view: application.SettingsView{
		AIConfig: application.AIConfigView{BaseURL: "https://api.openai.com/v1", ModelName: "gpt-4o-mini", APIKeySet: true},
		SourceConfig: domain.SourceConfig{MarketQuotesEnabled: true},
	}}
	r := newRouterWithSettings(t, fake)

	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body application.SettingsView
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v body=%s", err, rec.Body.String())
	}
	if body.AIConfig.BaseURL != "https://api.openai.com/v1" {
		t.Fatalf("unexpected body: %+v", body)
	}
	if body.AIConfig.APIKey != "" {
		t.Fatalf("expected masked api_key, got %q", body.AIConfig.APIKey)
	}
	if !body.AIConfig.APIKeySet {
		t.Fatal("expected api_key_set=true")
	}
}

func TestPutSettingsUpdatesAIAndSource(t *testing.T) {
	fake := &fakeSettings{}
	r := newRouterWithSettings(t, fake)

	payload := map[string]any{
		"ai_config": map[string]any{
			"base_url":   "https://api.example.com/v1",
			"api_key":    "new-secret",
			"model_name": "gpt-4o-mini",
		},
		"source_config": map[string]any{
			"market_quotes_enabled": false,
			"information_sources":   []any{},
		},
	}
	raw, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if fake.lastAIUpdate == nil || fake.lastAIUpdate.APIKey == nil || *fake.lastAIUpdate.APIKey != "new-secret" {
		t.Fatalf("unexpected AI update: %+v", fake.lastAIUpdate)
	}
	if fake.lastSourceUpdate == nil || fake.lastSourceUpdate.MarketQuotesEnabled {
		t.Fatalf("unexpected source update: %+v", fake.lastSourceUpdate)
	}
}
```

- [ ] **Step 2: Implement handler**

Create `backend/internal/interfaces/http/handlers_settings.go`:

```go
package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type SettingsUseCase interface {
	View(ctx context.Context) (application.SettingsView, error)
	UpdateAIConfig(ctx context.Context, patch application.AIConfigUpdate) error
	UpdateSourceConfig(ctx context.Context, cfg domain.SourceConfig) error
}

type SettingsHandler struct {
	useCase SettingsUseCase
}

func (h SettingsHandler) Get(c *gin.Context) {
	view, err := h.useCase.View(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	c.JSON(http.StatusOK, view)
}

type updateSettingsRequest struct {
	AIConfig     *application.AIConfigUpdate `json:"ai_config,omitempty"`
	SourceConfig *domain.SourceConfig        `json:"source_config,omitempty"`
}

func (h SettingsHandler) Put(c *gin.Context) {
	var req updateSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	ctx := c.Request.Context()
	if req.AIConfig != nil {
		if err := h.useCase.UpdateAIConfig(ctx, *req.AIConfig); err != nil {
			writeMappedError(c, err)
			return
		}
	}
	if req.SourceConfig != nil {
		if err := h.useCase.UpdateSourceConfig(ctx, *req.SourceConfig); err != nil {
			writeMappedError(c, err)
			return
		}
	}
	c.Status(http.StatusNoContent)
}
```

- [ ] **Step 3: Wire into router**

Edit `backend/internal/interfaces/http/router.go`. Extend `RouterArgs` and register routes:

```go
type RouterArgs struct {
	PortfolioUseCase PortfolioUseCase
	SettingsUseCase  SettingsUseCase
	AllowedOrigins   []string
}
```

Inside `NewRouter`, after the existing `handler := Handler{...}` line, add:

```go
	settings := SettingsHandler{useCase: args.SettingsUseCase}
```

Inside the `api := router.Group("/api")` block, add:

```go
		api.GET("/settings", settings.Get)
		api.PUT("/settings", requireJSONContentType(), settings.Put)
```

- [ ] **Step 4: Run test to confirm pass**

```bash
cd backend && go test ./internal/interfaces/http/ -v
```

Expected: All HTTP tests PASS (including existing `router_test.go`).

- [ ] **Step 5: Commit**

```bash
git add backend/internal/interfaces/http/
git commit -m "Add /api/settings GET+PUT with masked view"
```

---

## Task 6: Backend — Wire DB and SettingsService into main.go

**Files:**
- Modify: `backend/main.go`

- [ ] **Step 1: Replace main.go**

Open `backend/main.go` and replace its body. Final content:

```go
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/infrastructure/ai"
	"market-backend/internal/infrastructure/db"
	"market-backend/internal/infrastructure/marketdata"
	"market-backend/internal/infrastructure/repository"
	"market-backend/internal/infrastructure/source"
	httpapi "market-backend/internal/interfaces/http"

	"github.com/gin-gonic/gin"
)

func main() {
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	port := envOrDefault("PORT", "8000")
	allowedOrigins := strings.Split(envOrDefault("ALLOWED_ORIGINS", "http://localhost:5173"), ",")
	dbPath := envOrDefault("DB_PATH", "./data/app.db")

	conn, err := db.Open(dbPath)
	if err != nil {
		log.Fatalf("db open: %v", err)
	}
	defer conn.Close()

	if err := db.Migrate(context.Background(), conn); err != nil {
		log.Fatalf("db migrate: %v", err)
	}

	settingsRepo := repository.NewSettingsRepository(conn)
	settingsService := application.NewSettingsService(settingsRepo)

	portfolioService := application.NewPortfolioService(application.PortfolioServiceArgs{
		MarketDataProvider: marketdata.NewProvider(marketdata.ProviderArgs{Timeout: 10 * time.Second}),
		SourceCollector: source.NewCollector(source.CollectorArgs{
			Timeout:     10 * time.Second,
			WebSearcher: ai.NewOpenAIWebSearcher(20 * time.Second),
		}),
		AIAnalyzer: ai.NewOpenAIAnalyzer(),
	})

	router := httpapi.NewRouter(httpapi.RouterArgs{
		PortfolioUseCase: portfolioService,
		SettingsUseCase:  settingsService,
		AllowedOrigins:   allowedOrigins,
	})

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("Server is running on :%s (db=%s)", port, dbPath)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server start failed: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("Server shutdown failed: %v", err)
	}
	log.Println("Server stopped")
}

func envOrDefault(key string, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}
```

- [ ] **Step 2: Add data/ to .gitignore**

Append to `backend/.gitignore` (create if missing — check first with `ls -la backend/`):

```
data/
```

If `.gitignore` exists at repo root (it does — see initial `git status`), append `backend/data/` there instead.

- [ ] **Step 3: Build and smoke-test**

```bash
cd backend && go build ./... && DB_PATH=./data/app.db go run . &
sleep 2
curl -sS http://localhost:8000/api/health
curl -sS http://localhost:8000/api/settings
curl -sS -X PUT http://localhost:8000/api/settings -H 'Content-Type: application/json' -d '{"ai_config":{"base_url":"https://api.openai.com/v1","api_key":"smoke-key","model_name":"gpt-4o-mini"}}'
curl -sS http://localhost:8000/api/settings
kill %1 || true
ls backend/data/
```

Expected:
- `/api/health` returns `{"status":"ok"...}`.
- First GET `/api/settings` returns defaults (`api_key_set:false`).
- PUT returns nothing (204).
- Second GET returns `api_key_set:true` with `api_key:""`.
- `backend/data/app.db` exists.

- [ ] **Step 4: Run full backend suite**

```bash
cd backend && go test ./...
```

Expected: ALL packages PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/main.go .gitignore
git commit -m "Wire SQLite + SettingsService into main, gitignore data/"
```

---

## Task 7: Frontend — Install dependencies + path alias

**Files:**
- Modify: `frontend/package.json`
- Modify: `frontend/tsconfig.app.json`
- Modify: `frontend/tsconfig.json`
- Modify: `frontend/vite.config.ts`
- Create: `frontend/src/lib/utils.ts`

- [ ] **Step 1: Install deps**

```bash
cd frontend && npm install react-router-dom@^6 zustand@^4 @tanstack/react-query@^5 @tanstack/react-query-devtools@^5 react-hook-form@^7 zod@^3 @hookform/resolvers@^3
cd frontend && npm install --save-dev @types/node
```

Note: `clsx` and `tailwind-merge` are already devDependencies; we will use them as runtime deps but tree-shaking handles it. Verify:

```bash
cd frontend && jq '.dependencies, .devDependencies' package.json
```

Expected: new deps appear in `dependencies`.

- [ ] **Step 2: Configure `@/*` alias**

Edit `frontend/tsconfig.app.json`. Inside `compilerOptions`, add:

```json
    "baseUrl": ".",
    "paths": { "@/*": ["src/*"] },
```

Place these alongside `"target"` etc. — they must be inside `compilerOptions`. Resulting file should look like:

```json
{
  "compilerOptions": {
    "tsBuildInfoFile": "./node_modules/.tmp/tsconfig.app.tsbuildinfo",
    "baseUrl": ".",
    "paths": { "@/*": ["src/*"] },
    "target": "es2023",
    "lib": ["ES2023", "DOM"],
    "module": "esnext",
    "types": ["vite/client"],
    "skipLibCheck": true,
    "moduleResolution": "bundler",
    "allowImportingTsExtensions": true,
    "verbatimModuleSyntax": true,
    "moduleDetection": "force",
    "noEmit": true,
    "jsx": "react-jsx",
    "noUnusedLocals": true,
    "noUnusedParameters": true,
    "erasableSyntaxOnly": true,
    "noFallthroughCasesInSwitch": true
  },
  "include": ["src"]
}
```

Open `frontend/tsconfig.json` and (if it has a root `compilerOptions`) add the same `baseUrl`+`paths`. If it only contains `references`, leave it.

- [ ] **Step 3: Configure Vite alias + vitest alias**

Replace `frontend/vite.config.ts` with:

```ts
import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'
import path from 'node:path'

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    proxy: {
      '/api': 'http://localhost:8000',
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: './src/test/setup.ts',
  },
})
```

- [ ] **Step 4: Create shadcn `cn` helper**

Create `frontend/src/lib/utils.ts`:

```ts
import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}
```

- [ ] **Step 5: Verify build still works**

```bash
cd frontend && npm run build
```

Expected: build succeeds (the alias is unused so far, but the config must compile).

- [ ] **Step 6: Commit**

```bash
git add frontend/package.json frontend/package-lock.json frontend/tsconfig.app.json frontend/tsconfig.json frontend/vite.config.ts frontend/src/lib/utils.ts
git commit -m "Frontend: install router/query/zustand/forms + add @/ alias"
```

---

## Task 8: Frontend — shadcn/ui base components + Tailwind theme

shadcn components are copy-paste — install them verbatim. We need: `button`, `input`, `label`, `card`. We are NOT using the shadcn CLI because tsconfig.json structure varies; manual install is deterministic.

**Files:**
- Modify: `frontend/tailwind.config.js`
- Modify: `frontend/src/index.css`
- Create: `frontend/src/components/ui/button.tsx`
- Create: `frontend/src/components/ui/input.tsx`
- Create: `frontend/src/components/ui/label.tsx`
- Create: `frontend/src/components/ui/card.tsx`

- [ ] **Step 1: Install runtime deps for shadcn components**

```bash
cd frontend && npm install class-variance-authority @radix-ui/react-slot @radix-ui/react-label
```

(`class-variance-authority` may already be a devDependency — moving it via this command makes it a regular dependency too; that's fine.)

- [ ] **Step 2: Update Tailwind config**

Replace `frontend/tailwind.config.js` with:

```js
/** @type {import('tailwindcss').Config} */
export default {
  darkMode: ['class'],
  content: [
    './index.html',
    './src/**/*.{js,ts,jsx,tsx}',
  ],
  theme: {
    extend: {
      colors: {
        border: 'hsl(var(--border))',
        input: 'hsl(var(--input))',
        ring: 'hsl(var(--ring))',
        background: 'hsl(var(--background))',
        foreground: 'hsl(var(--foreground))',
        primary: {
          DEFAULT: 'hsl(var(--primary))',
          foreground: 'hsl(var(--primary-foreground))',
        },
        secondary: {
          DEFAULT: 'hsl(var(--secondary))',
          foreground: 'hsl(var(--secondary-foreground))',
        },
        destructive: {
          DEFAULT: 'hsl(var(--destructive))',
          foreground: 'hsl(var(--destructive-foreground))',
        },
        muted: {
          DEFAULT: 'hsl(var(--muted))',
          foreground: 'hsl(var(--muted-foreground))',
        },
        accent: {
          DEFAULT: 'hsl(var(--accent))',
          foreground: 'hsl(var(--accent-foreground))',
        },
        popover: {
          DEFAULT: 'hsl(var(--popover))',
          foreground: 'hsl(var(--popover-foreground))',
        },
        card: {
          DEFAULT: 'hsl(var(--card))',
          foreground: 'hsl(var(--card-foreground))',
        },
      },
      borderRadius: {
        lg: 'var(--radius)',
        md: 'calc(var(--radius) - 2px)',
        sm: 'calc(var(--radius) - 4px)',
      },
    },
  },
  plugins: [],
}
```

- [ ] **Step 3: Update index.css with shadcn variables**

Replace `frontend/src/index.css` with:

```css
@tailwind base;
@tailwind components;
@tailwind utilities;

@layer base {
  :root {
    --background: 0 0% 100%;
    --foreground: 222.2 84% 4.9%;
    --card: 0 0% 100%;
    --card-foreground: 222.2 84% 4.9%;
    --popover: 0 0% 100%;
    --popover-foreground: 222.2 84% 4.9%;
    --primary: 222.2 47.4% 11.2%;
    --primary-foreground: 210 40% 98%;
    --secondary: 210 40% 96.1%;
    --secondary-foreground: 222.2 47.4% 11.2%;
    --muted: 210 40% 96.1%;
    --muted-foreground: 215.4 16.3% 46.9%;
    --accent: 210 40% 96.1%;
    --accent-foreground: 222.2 47.4% 11.2%;
    --destructive: 0 84.2% 60.2%;
    --destructive-foreground: 210 40% 98%;
    --border: 214.3 31.8% 91.4%;
    --input: 214.3 31.8% 91.4%;
    --ring: 222.2 84% 4.9%;
    --radius: 0.5rem;
  }
}

@layer base {
  * { @apply border-border; }
  body { @apply bg-background text-foreground; }
}
```

- [ ] **Step 4: Create `button.tsx`**

Create `frontend/src/components/ui/button.tsx`:

```tsx
import * as React from 'react'
import { Slot } from '@radix-ui/react-slot'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '@/lib/utils'

const buttonVariants = cva(
  'inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-md text-sm font-medium ring-offset-background transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:pointer-events-none disabled:opacity-50',
  {
    variants: {
      variant: {
        default: 'bg-primary text-primary-foreground hover:bg-primary/90',
        destructive: 'bg-destructive text-destructive-foreground hover:bg-destructive/90',
        outline: 'border border-input bg-background hover:bg-accent hover:text-accent-foreground',
        secondary: 'bg-secondary text-secondary-foreground hover:bg-secondary/80',
        ghost: 'hover:bg-accent hover:text-accent-foreground',
        link: 'text-primary underline-offset-4 hover:underline',
      },
      size: {
        default: 'h-10 px-4 py-2',
        sm: 'h-9 rounded-md px-3',
        lg: 'h-11 rounded-md px-8',
        icon: 'h-10 w-10',
      },
    },
    defaultVariants: { variant: 'default', size: 'default' },
  },
)

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {
  asChild?: boolean
}

export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, asChild = false, ...props }, ref) => {
    const Comp = asChild ? Slot : 'button'
    return <Comp className={cn(buttonVariants({ variant, size, className }))} ref={ref} {...props} />
  },
)
Button.displayName = 'Button'

export { buttonVariants }
```

- [ ] **Step 5: Create `input.tsx`**

Create `frontend/src/components/ui/input.tsx`:

```tsx
import * as React from 'react'
import { cn } from '@/lib/utils'

export type InputProps = React.InputHTMLAttributes<HTMLInputElement>

export const Input = React.forwardRef<HTMLInputElement, InputProps>(({ className, type, ...props }, ref) => {
  return (
    <input
      type={type}
      ref={ref}
      className={cn(
        'flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm ring-offset-background file:border-0 file:bg-transparent file:text-sm file:font-medium placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-50',
        className,
      )}
      {...props}
    />
  )
})
Input.displayName = 'Input'
```

- [ ] **Step 6: Create `label.tsx`**

Create `frontend/src/components/ui/label.tsx`:

```tsx
import * as React from 'react'
import * as LabelPrimitive from '@radix-ui/react-label'
import { cn } from '@/lib/utils'

export const Label = React.forwardRef<
  React.ComponentRef<typeof LabelPrimitive.Root>,
  React.ComponentPropsWithoutRef<typeof LabelPrimitive.Root>
>(({ className, ...props }, ref) => (
  <LabelPrimitive.Root
    ref={ref}
    className={cn('text-sm font-medium leading-none peer-disabled:cursor-not-allowed peer-disabled:opacity-70', className)}
    {...props}
  />
))
Label.displayName = LabelPrimitive.Root.displayName
```

- [ ] **Step 7: Create `card.tsx`**

Create `frontend/src/components/ui/card.tsx`:

```tsx
import * as React from 'react'
import { cn } from '@/lib/utils'

export const Card = React.forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement>>(
  ({ className, ...props }, ref) => (
    <div ref={ref} className={cn('rounded-lg border bg-card text-card-foreground shadow-sm', className)} {...props} />
  ),
)
Card.displayName = 'Card'

export const CardHeader = React.forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement>>(
  ({ className, ...props }, ref) => (
    <div ref={ref} className={cn('flex flex-col space-y-1.5 p-6', className)} {...props} />
  ),
)
CardHeader.displayName = 'CardHeader'

export const CardTitle = React.forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement>>(
  ({ className, ...props }, ref) => (
    <div ref={ref} className={cn('text-lg font-semibold leading-none tracking-tight', className)} {...props} />
  ),
)
CardTitle.displayName = 'CardTitle'

export const CardDescription = React.forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement>>(
  ({ className, ...props }, ref) => (
    <div ref={ref} className={cn('text-sm text-muted-foreground', className)} {...props} />
  ),
)
CardDescription.displayName = 'CardDescription'

export const CardContent = React.forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement>>(
  ({ className, ...props }, ref) => (
    <div ref={ref} className={cn('p-6 pt-0', className)} {...props} />
  ),
)
CardContent.displayName = 'CardContent'

export const CardFooter = React.forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement>>(
  ({ className, ...props }, ref) => (
    <div ref={ref} className={cn('flex items-center p-6 pt-0', className)} {...props} />
  ),
)
CardFooter.displayName = 'CardFooter'
```

- [ ] **Step 8: Confirm build**

```bash
cd frontend && npm run build
```

Expected: build succeeds. Existing tests still pass:

```bash
cd frontend && npm run test
```

Expected: PASS (no test changes yet).

- [ ] **Step 9: Commit**

```bash
git add frontend/tailwind.config.js frontend/src/index.css frontend/src/components/ui/ frontend/package.json frontend/package-lock.json
git commit -m "Frontend: add shadcn base components (button/input/label/card) + theme"
```

---

## Task 9: Frontend — Router shell + AppLayout + QueryClient

**Files:**
- Create: `frontend/src/lib/query-client.ts`
- Create: `frontend/src/layouts/AppLayout.tsx`
- Create: `frontend/src/router.tsx`
- Modify: `frontend/src/main.tsx`
- Modify: `frontend/src/App.tsx` (becomes router root)
- Create: `frontend/src/pages/QuickAnalyzePage.tsx` (temporary stub — re-exports existing workbench JSX; full refactor in Task 11)

- [ ] **Step 1: Create QueryClient**

Create `frontend/src/lib/query-client.ts`:

```ts
import { QueryClient } from '@tanstack/react-query'

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
})
```

- [ ] **Step 2: Create AppLayout**

Create `frontend/src/layouts/AppLayout.tsx`:

```tsx
import { NavLink, Outlet } from 'react-router-dom'
import { Settings as SettingsIcon, TrendingUp } from 'lucide-react'
import { cn } from '@/lib/utils'

const navItems = [
  { to: '/', label: '快速分析', icon: TrendingUp },
  { to: '/settings', label: '设置', icon: SettingsIcon },
]

export function AppLayout() {
  return (
    <div className="flex min-h-screen bg-slate-50 text-slate-900">
      <aside className="hidden w-56 shrink-0 border-r border-slate-200 bg-white p-4 md:block">
        <div className="mb-6 flex items-center gap-2 text-base font-semibold">
          <TrendingUp className="h-5 w-5 text-indigo-600" />
          AI 基金分析
        </div>
        <nav className="flex flex-col gap-1">
          {navItems.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.to === '/'}
              className={({ isActive }) =>
                cn(
                  'flex items-center gap-2 rounded-md px-3 py-2 text-sm',
                  isActive ? 'bg-slate-900 text-white' : 'text-slate-700 hover:bg-slate-100',
                )
              }
            >
              <item.icon className="h-4 w-4" />
              {item.label}
            </NavLink>
          ))}
        </nav>
      </aside>
      <main className="flex-1 px-4 py-6 md:px-8">
        <div className="mx-auto max-w-6xl">
          <Outlet />
        </div>
      </main>
    </div>
  )
}
```

- [ ] **Step 3: Create temporary page wrappers**

Both pages will be replaced in Task 10 (Settings) and Task 11 (QuickAnalyze). For now we just need the router to compile and the existing workbench to keep working unchanged at `/`.

Create `frontend/src/pages/SettingsPage.tsx`:

```tsx
export function SettingsPage() {
  return <div>Settings (work in progress)</div>
}
```

Create `frontend/src/pages/QuickAnalyzePage.tsx` (wraps existing App default — App.tsx is **not modified** in this task):

```tsx
import App from '@/App'

export function QuickAnalyzePage() {
  return <App />
}
```

- [ ] **Step 4: Create router**

Create `frontend/src/router.tsx`:

```tsx
import { createBrowserRouter } from 'react-router-dom'
import { AppLayout } from '@/layouts/AppLayout'
import { QuickAnalyzePage } from '@/pages/QuickAnalyzePage'
import { SettingsPage } from '@/pages/SettingsPage'

export const router = createBrowserRouter([
  {
    path: '/',
    element: <AppLayout />,
    children: [
      { index: true, element: <QuickAnalyzePage /> },
      { path: 'settings', element: <SettingsPage /> },
    ],
  },
])
```

- [ ] **Step 5: Update main.tsx**

Replace `frontend/src/main.tsx` with:

```tsx
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClientProvider } from '@tanstack/react-query'
import { RouterProvider } from 'react-router-dom'
import './index.css'
import { queryClient } from '@/lib/query-client'
import { router } from '@/router'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
)
```

- [ ] **Step 6: Build + tests**

```bash
cd frontend && npm run build && npm run test
```

Expected:
- Build PASS.
- All existing tests PASS. `App.tsx` is untouched in this task, so `config.test.ts` / `api.test.ts` / `holdings.test.ts` continue to pass.

- [ ] **Step 7: Manual smoke**

```bash
cd frontend && npm run dev
# Open http://localhost:5173 -> should show sidebar + existing workbench
# Open http://localhost:5173/settings -> should show "Settings (work in progress)"
```

- [ ] **Step 8: Commit**

```bash
git add frontend/src/lib/query-client.ts frontend/src/layouts/ frontend/src/pages/ frontend/src/router.tsx frontend/src/main.tsx
git commit -m "Frontend: mount router + AppLayout with QueryClientProvider"
```

---

## Task 10: Frontend — Settings API client + SettingsPage

**Files:**
- Create: `frontend/src/lib/settings-api.ts`
- Create: `frontend/src/lib/settings-api.test.ts`
- Modify: `frontend/src/pages/SettingsPage.tsx`
- Create: `frontend/src/pages/SettingsPage.test.tsx`

- [ ] **Step 1: Define API types**

Create `frontend/src/lib/settings-api.ts`:

```ts
import axios from 'axios'
import type { SourceConfig } from '@/types'

export type AIConfigView = {
  base_url: string
  api_key: string
  api_key_set: boolean
  model_name: string
  tushare_token: string
  tushare_token_set: boolean
}

export type SettingsView = {
  ai_config: AIConfigView
  source_config: SourceConfig
}

export type AIConfigUpdate = Partial<{
  base_url: string
  api_key: string
  model_name: string
  tushare_token: string
}>

export type SettingsUpdate = {
  ai_config?: AIConfigUpdate
  source_config?: SourceConfig
}

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 15_000,
})

export async function fetchSettings(): Promise<SettingsView> {
  const res = await client.get<SettingsView>('/settings')
  return res.data
}

export async function updateSettings(payload: SettingsUpdate): Promise<void> {
  await client.put('/settings', payload)
}
```

- [ ] **Step 2: Write API test**

Create `frontend/src/lib/settings-api.test.ts`:

```ts
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('settings-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => {
    vi.clearAllMocks()
  })

  it('GET /settings returns the parsed view', async () => {
    mockedAxios.get.mockResolvedValueOnce({
      data: {
        ai_config: { base_url: 'x', api_key: '', api_key_set: true, model_name: 'm', tushare_token: '', tushare_token_set: false },
        source_config: { market_quotes_enabled: true, information_sources: [] },
      },
    })
    const { fetchSettings } = await import('./settings-api')
    const result = await fetchSettings()
    expect(result.ai_config.api_key_set).toBe(true)
    expect(result.source_config.market_quotes_enabled).toBe(true)
  })

  it('PUT /settings sends partial ai_config', async () => {
    mockedAxios.put.mockResolvedValueOnce({})
    const { updateSettings } = await import('./settings-api')
    await updateSettings({ ai_config: { base_url: 'b', api_key: 'k' } })
    expect(mockedAxios.put).toHaveBeenCalledWith('/settings', { ai_config: { base_url: 'b', api_key: 'k' } })
  })
})
```

- [ ] **Step 3: Run test to confirm it fails on first import**

```bash
cd frontend && npm run test -- settings-api
```

Expected: PASS if step 1 was completed; FAIL if you skipped step 1.

- [ ] **Step 4: Implement SettingsPage**

Replace `frontend/src/pages/SettingsPage.tsx` with:

```tsx
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from 'zod'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { fetchSettings, updateSettings, type SettingsView } from '@/lib/settings-api'

const formSchema = z.object({
  base_url: z.string().url('请输入有效的 URL'),
  api_key: z.string(),
  model_name: z.string().min(1, '不能为空'),
  tushare_token: z.string(),
})

type FormValues = z.infer<typeof formSchema>

export function SettingsPage() {
  const queryClient = useQueryClient()
  const { data, isLoading, isError, error } = useQuery<SettingsView>({
    queryKey: ['settings'],
    queryFn: fetchSettings,
  })

  const form = useForm<FormValues>({
    resolver: zodResolver(formSchema),
    values: data
      ? {
          base_url: data.ai_config.base_url,
          api_key: '',
          model_name: data.ai_config.model_name,
          tushare_token: '',
        }
      : undefined,
  })

  const mutation = useMutation({
    mutationFn: (values: FormValues) =>
      updateSettings({
        ai_config: {
          base_url: values.base_url,
          api_key: values.api_key || undefined,
          model_name: values.model_name,
          tushare_token: values.tushare_token || undefined,
        },
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['settings'] }),
  })

  if (isLoading) return <p className="text-sm text-slate-500">加载中…</p>
  if (isError) return <p className="text-sm text-red-600">加载失败: {String(error)}</p>

  const apiKeySet = data?.ai_config.api_key_set
  const tushareSet = data?.ai_config.tushare_token_set

  return (
    <Card>
      <CardHeader>
        <CardTitle>系统配置</CardTitle>
        <CardDescription>
          配置 AI 接口与 TuShare 凭据。密钥保存在后端 SQLite 中，不在前端 localStorage 持久化。
        </CardDescription>
      </CardHeader>
      <CardContent>
        <form
          onSubmit={form.handleSubmit((values) => mutation.mutate(values))}
          className="grid grid-cols-1 gap-4 md:grid-cols-2"
        >
          <div className="space-y-2">
            <Label htmlFor="base_url">API Base URL</Label>
            <Input id="base_url" {...form.register('base_url')} />
            {form.formState.errors.base_url && (
              <p className="text-xs text-red-600">{form.formState.errors.base_url.message}</p>
            )}
          </div>
          <div className="space-y-2">
            <Label htmlFor="api_key">API Key {apiKeySet && <span className="text-xs text-slate-500">(已配置)</span>}</Label>
            <Input
              id="api_key"
              type="password"
              placeholder={apiKeySet ? '••••••• 留空则不修改' : '请输入'}
              {...form.register('api_key')}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="model_name">Model Name</Label>
            <Input id="model_name" {...form.register('model_name')} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="tushare_token">
              TuShare Token {tushareSet && <span className="text-xs text-slate-500">(已配置)</span>}
            </Label>
            <Input
              id="tushare_token"
              type="password"
              placeholder={tushareSet ? '••••••• 留空则不修改' : '可选'}
              {...form.register('tushare_token')}
            />
          </div>
          <div className="md:col-span-2 flex items-center gap-3">
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '保存中…' : '保存'}
            </Button>
            {mutation.isSuccess && <span className="text-sm text-emerald-600">已保存</span>}
            {mutation.isError && <span className="text-sm text-red-600">保存失败</span>}
          </div>
        </form>
      </CardContent>
    </Card>
  )
}
```

- [ ] **Step 5: Write SettingsPage smoke test**

Create `frontend/src/pages/SettingsPage.test.tsx`:

```tsx
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { SettingsPage } from './SettingsPage'

vi.mock('@/lib/settings-api', () => ({
  fetchSettings: vi.fn(),
  updateSettings: vi.fn(),
}))

import { fetchSettings, updateSettings } from '@/lib/settings-api'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <SettingsPage />
    </QueryClientProvider>,
  )
}

describe('SettingsPage', () => {
  beforeEach(() => {
    vi.mocked(fetchSettings).mockResolvedValue({
      ai_config: {
        base_url: 'https://api.openai.com/v1',
        api_key: '',
        api_key_set: true,
        model_name: 'gpt-4o-mini',
        tushare_token: '',
        tushare_token_set: false,
      },
      source_config: { market_quotes_enabled: true, information_sources: [] },
    })
    vi.mocked(updateSettings).mockResolvedValue()
  })

  it('renders existing values with masked secrets', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByLabelText(/API Base URL/i)).toHaveValue('https://api.openai.com/v1'))
    expect(screen.getByLabelText(/Model Name/i)).toHaveValue('gpt-4o-mini')
    expect(screen.getByText(/\(已配置\)/)).toBeInTheDocument()
  })

  it('submits a partial update', async () => {
    const user = userEvent.setup()
    renderPage()
    await waitFor(() => screen.getByLabelText(/API Base URL/i))
    await user.clear(screen.getByLabelText(/Model Name/i))
    await user.type(screen.getByLabelText(/Model Name/i), 'gpt-4o')
    await user.click(screen.getByRole('button', { name: /保存/ }))
    await waitFor(() => expect(updateSettings).toHaveBeenCalledTimes(1))
    expect(vi.mocked(updateSettings).mock.calls[0][0].ai_config?.model_name).toBe('gpt-4o')
  })
})
```

- [ ] **Step 6: Run tests**

```bash
cd frontend && npm run test
```

Expected: ALL tests PASS, including the new ones and existing `config.test.ts`, `api.test.ts`, `holdings.test.ts`.

- [ ] **Step 7: Manual smoke**

```bash
# Backend still running from Task 6 step 3. If not:
cd backend && DB_PATH=./data/app.db go run . &
cd frontend && npm run dev
```

Open `http://localhost:5173/settings`. Fill the form, save. Refresh — the values (other than secrets) come back. Backend GET should now show `api_key_set:true`.

- [ ] **Step 8: Commit**

```bash
git add frontend/src/lib/settings-api.ts frontend/src/lib/settings-api.test.ts frontend/src/pages/SettingsPage.tsx frontend/src/pages/SettingsPage.test.tsx
git commit -m "Frontend: implement /settings page with masked-secret form"
```

---

## Task 11: Frontend — Refactor QuickAnalyzePage to read config from backend

**Files:**
- Modify: `frontend/src/App.tsx`
- Modify: `frontend/src/pages/QuickAnalyzePage.tsx`

Goal: stop reading `localStorage` in the workbench. Pull `ai_config` and `source_config` via TanStack Query. If `api_key_set` is false, show a banner pointing at `/settings`. When analyzing, send the *resolved* config (we need plaintext for analyzePortfolio). We fetch from backend via a new endpoint `/api/settings/raw` …

Actually we do NOT want to send raw secrets back to the browser. Reuse the existing `POST /api/portfolio/analyze` flow but pass the request body **without** ai_config; the backend will fall back to the configured settings. To keep this Phase minimal we:

1. Backend: in `PortfolioService.AnalyzePortfolio`, if the inbound `ai_config.api_key` is empty AND `SettingsService` has one, substitute it. This keeps the existing tests intact (they pass non-empty api_key explicitly).
2. Frontend: send `ai_config = { base_url, model_name }` only (no secrets). The backend fills the rest.

- [ ] **Step 1: Widen the SettingsUseCase interface**

The portfolio handler needs read access to stored AI config. Edit `backend/internal/interfaces/http/handlers_settings.go` and add one method to the `SettingsUseCase` interface:

```go
type SettingsUseCase interface {
	View(ctx context.Context) (application.SettingsView, error)
	UpdateAIConfig(ctx context.Context, patch application.AIConfigUpdate) error
	UpdateSourceConfig(ctx context.Context, cfg domain.SourceConfig) error
	GetAIConfig(ctx context.Context) (domain.AIConfig, error)
}
```

`SettingsService.GetAIConfig` already exists from Task 4 — verify with `grep -n "GetAIConfig" backend/internal/application/settings_service.go`.

- [ ] **Step 2: Edit handlers.go to inject settings into the analyze handler**

Edit `backend/internal/interfaces/http/handlers.go`. Replace the `Handler` struct definition and the entire `AnalyzePortfolio` method with:

```go
type Handler struct {
	portfolioUseCase PortfolioUseCase
	settingsUseCase  SettingsUseCase // may be nil in tests
}

func (h Handler) AnalyzePortfolio(c *gin.Context) {
	var req analyzePortfolioRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if len(req.Holdings) == 0 {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", "holdings are required")
		return
	}

	holdings := make([]domain.Holding, 0, len(req.Holdings))
	for _, input := range req.Holdings {
		holding, err := domain.NewHolding(input.Code, input.Amount)
		if err != nil {
			writeMappedError(c, err)
			return
		}
		holdings = append(holdings, holding)
	}

	aiConfig := req.AIConfig
	if (aiConfig.APIKey == "" || aiConfig.BaseURL == "") && h.settingsUseCase != nil {
		if stored, err := h.settingsUseCase.GetAIConfig(c.Request.Context()); err == nil {
			if aiConfig.APIKey == "" {
				aiConfig.APIKey = stored.APIKey
			}
			if aiConfig.BaseURL == "" {
				aiConfig.BaseURL = stored.BaseURL
			}
			if aiConfig.ModelName == "" {
				aiConfig.ModelName = stored.ModelName
			}
			if aiConfig.TushareToken == "" {
				aiConfig.TushareToken = stored.TushareToken
			}
		}
	}

	analysis, err := h.portfolioUseCase.AnalyzePortfolio(c.Request.Context(), application.AnalyzePortfolioCommand{
		Holdings:     holdings,
		AIConfig:     aiConfig,
		SourceConfig: req.SourceConfig,
	})
	if err != nil {
		writeMappedError(c, err)
		return
	}

	c.JSON(http.StatusOK, analysis)
}
```

You may also need to add `"context"` to the imports if not already present (Gin handler doesn't need it directly, but the test file we will edit does).

- [ ] **Step 3: Wire settingsUseCase into the Handler in router.go**

Edit `backend/internal/interfaces/http/router.go`. Replace the line `handler := Handler{portfolioUseCase: args.PortfolioUseCase}` with:

```go
	handler := Handler{
		portfolioUseCase: args.PortfolioUseCase,
		settingsUseCase:  args.SettingsUseCase,
	}
```

- [ ] **Step 4: Update existing test stubs**

`backend/internal/interfaces/http/handlers_settings_test.go` (created in Task 5) declares `stubPortfolioUseCase` and a `fakeSettings` that already satisfies the widened interface — except it does not yet implement `GetAIConfig`. Add it:

```go
func (f *fakeSettings) GetAIConfig(_ context.Context) (domain.AIConfig, error) {
	return domain.AIConfig{}, nil
}
```

Open `backend/internal/interfaces/http/router_test.go` and check whether any test constructs `RouterArgs` without `SettingsUseCase`. If it does and only hits `/api/portfolio/analyze` or `/api/health`, the nil check in the handler protects us — no change required. If a test calls `/api/settings`, it would need a stub; in Phase 0 only the new tests do that and they already provide `fakeSettings`.

- [ ] **Step 5: Verify backend tests**

```bash
cd backend && go test ./...
```

Expected: ALL packages PASS.

- [ ] **Step 6: Refactor frontend QuickAnalyzePage**

Replace `frontend/src/pages/QuickAnalyzePage.tsx` with:

```tsx
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'

import { HoldingsEditor } from '@/components/HoldingsEditor'
import { ReportPanel } from '@/components/ReportPanel'
import { SourceResultsPanel } from '@/components/SourceResultsPanel'
import { SummaryCard } from '@/components/SummaryCard'
import { analyzePortfolio, getApiErrorMessage } from '@/lib/api'
import { fetchSettings, type SettingsView } from '@/lib/settings-api'
import { parseHoldingDrafts } from '@/lib/holdings'
import type { HoldingDraft, PortfolioAnalysis } from '@/types'

export function QuickAnalyzePage() {
  const { data: settings } = useQuery<SettingsView>({ queryKey: ['settings'], queryFn: fetchSettings })

  const [holdings, setHoldings] = useState<HoldingDraft[]>([{ code: '', amount: '' }])
  const [isAnalyzing, setIsAnalyzing] = useState(false)
  const [analysis, setAnalysis] = useState<PortfolioAnalysis | null>(null)
  const [error, setError] = useState('')

  const apiKeyConfigured = !!settings?.ai_config.api_key_set

  const handleAnalyze = async () => {
    if (!apiKeyConfigured) {
      setError('请先在 /settings 配置 API Key')
      return
    }
    const parsed = parseHoldingDrafts(holdings)
    if (parsed.error) {
      setError(parsed.error)
      return
    }
    setIsAnalyzing(true)
    setError('')
    setAnalysis(null)
    try {
      const response = await analyzePortfolio({
        holdings: parsed.holdings,
        ai_config: {
          base_url: settings!.ai_config.base_url,
          api_key: '', // backend fills from settings
          model_name: settings!.ai_config.model_name,
          tushare_token: '',
        },
        source_config: settings!.source_config,
      })
      setAnalysis(response)
    } catch (err) {
      setError(getApiErrorMessage(err))
    } finally {
      setIsAnalyzing(false)
    }
  }

  return (
    <div className="space-y-5">
      <header>
        <h1 className="text-2xl font-bold tracking-normal text-slate-950 md:text-3xl">快速分析</h1>
        <p className="mt-2 max-w-2xl text-sm text-slate-500">
          单次组合分析（不会保存历史）。完整组合管理见后续 Phase。
        </p>
      </header>

      {!apiKeyConfigured && (
        <div className="rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-800">
          尚未配置 API Key。请前往 <Link to="/settings" className="font-medium underline">/settings</Link>。
        </div>
      )}

      <div className="grid grid-cols-1 gap-5 lg:grid-cols-[360px_minmax(0,1fr)]">
        <HoldingsEditor
          holdings={holdings}
          error={error}
          isAnalyzing={isAnalyzing}
          onChange={setHoldings}
          onAnalyze={handleAnalyze}
        />
        <div className="space-y-5">
          {analysis ? <SummaryCard analysis={analysis} /> : null}
          {analysis ? <SourceResultsPanel sourceResults={analysis.source_results} /> : null}
          <ReportPanel report={analysis?.report ?? ''} isAnalyzing={isAnalyzing} />
        </div>
      </div>
    </div>
  )
}
```

- [ ] **Step 7: Strip the old App.tsx body**

Replace `frontend/src/App.tsx` with:

```tsx
// Phase 0: this file is intentionally left empty.
// The workbench lives at /pages/QuickAnalyzePage.tsx and is mounted by /router.tsx.
// `App.tsx` is retained as a placeholder until Phase 1 removes the file entirely.
export {}
```

- [ ] **Step 8: Verify no stale imports**

```bash
grep -rn "from './App'\|from '@/App'\|from '../App'" frontend/src
```

Expected: NO matches. Task 9 step 3 created `QuickAnalyzePage.tsx` that imported `App` — that file is now overwritten by Step 6 above, so the reference is gone.

- [ ] **Step 9: Run all tests**

```bash
cd frontend && npm run test
cd backend && go test ./...
```

Expected: ALL tests PASS in both.

- [ ] **Step 10: Manual smoke (the moment of truth)**

```bash
# fresh start
rm -rf backend/data
cd backend && DB_PATH=./data/app.db go run . &
cd frontend && npm run dev
```

1. Open `http://localhost:5173/settings`. See empty form. Fill in `API Base URL`, paste real `API Key`, set `Model Name`, click save.
2. Navigate to `/`. The "尚未配置 API Key" banner should be GONE.
3. Enter a holding (e.g. `000001 1000`), click analyze. Should complete successfully (backend pulled the API key from settings).
4. Kill backend, restart it. Refresh `/settings` — values are still there. Run another analysis — still works.

- [ ] **Step 11: Commit**

```bash
git add backend/internal/interfaces/http/ frontend/src/pages/QuickAnalyzePage.tsx frontend/src/App.tsx
git commit -m "Backend AI key fallback to settings; frontend workbench reads /api/settings"
```

---

## Task 12: Verification + README + final commit

- [ ] **Step 1: Full backend test sweep**

```bash
cd backend && go test ./... -count=1
```

Expected: PASS.

- [ ] **Step 2: Full frontend test sweep**

```bash
cd frontend && npm run test -- --run
cd frontend && npm run lint
cd frontend && npm run build
```

Expected: ALL three PASS.

- [ ] **Step 3: End-to-end smoke checklist**

Manual checks against running stack:

- [ ] `curl http://localhost:8000/api/health` → 200 ok
- [ ] `curl http://localhost:8000/api/settings` → 200 with `api_key_set` boolean
- [ ] Browser `/` shows workbench with sidebar
- [ ] Browser `/settings` shows form
- [ ] Save settings → restart backend → settings persisted
- [ ] Analyze flow works without re-entering API key
- [ ] Existing `POST /api/portfolio/analyze` with full `ai_config` in body still works (run a quick curl with a real key):

```bash
curl -sS -X POST http://localhost:8000/api/portfolio/analyze \
  -H 'Content-Type: application/json' \
  -d '{"holdings":[{"code":"000001","amount":1000}],"ai_config":{"base_url":"https://api.openai.com/v1","api_key":"sk-...","model_name":"gpt-4o-mini","tushare_token":""},"source_config":{"market_quotes_enabled":true,"information_sources":[]}}' | head -c 500
```

- [ ] **Step 4: Update README**

Append to `README.md` after the existing "## 配置" section:

```markdown
## 持久化 (Phase 0)

后端使用本地 SQLite 数据库（默认 `./backend/data/app.db`，可通过 `DB_PATH` 环境变量覆盖）。所有应用配置（AI Key、TuShare Token、信息源配置）通过 `/api/settings` 端点存储到该数据库；前端不再使用 `localStorage` 保存密钥。

数据库文件包含明文凭据。请妥善设置文件权限，不要将 `data/` 提交到 git（已加入 `.gitignore`）。
```

- [ ] **Step 5: Final commit**

```bash
git add README.md
git commit -m "Docs: persistence + settings center (Phase 0)"
```

- [ ] **Step 6: Verify clean working tree**

```bash
git status
```

Expected: working tree clean, all Phase 0 commits present.

```bash
git log --oneline -10
```

Expected: 7-9 Phase 0 commits since the PRD commit `3f62cd1`.

---

## Self-Review Notes

- **Spec coverage**: Every Phase 0 deliverable in `2026-05-28-enterprise-features-design.md` is mapped to a task above.
- **No placeholders**: every code block is complete; no "TODO" markers.
- **Type consistency**: `SettingsView` shape in backend matches the TypeScript `SettingsView` in `settings-api.ts`. `AIConfigView` (Go) ↔ `AIConfigView` (TS). `AIConfigUpdate` (Go) ↔ `AIConfigUpdate` (TS partial).
- **DRY**: No duplicated code; shadcn components are copied once.
- **YAGNI**: zustand installed but no store created; report template / analysis run tables deferred to later phases.
- **Existing tests preserved**: backend `PortfolioService` interface unchanged; the only handler change is a nil-safe fallback that does nothing when `settingsUseCase` is nil.
