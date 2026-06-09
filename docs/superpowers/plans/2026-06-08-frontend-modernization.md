# Frontend Modernization & UX Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the AI 基金分析系统 frontend a unified "calm professional" visual language, dark mode, mobile navigation, modern loading/empty/error/toast states, and refactor the three highest-traffic flows (dashboard, portfolio detail, analyze) — without touching the backend.

**Architecture:** Incremental, in-place refactor on the existing stack. Route components through the already-declared shadcn CSS tokens (instead of hardcoded `slate-*`/`indigo-*`), add a `.dark` token block, a `ThemeProvider`, and a small set of reusable primitives (`Delta`, `Skeleton`, `EmptyState`, `ErrorState`, `PageHeader`, `Tabs`, `Sheet`). Then rebuild the dashboard, portfolio detail (tabbed workbench), and analyze flows on top of those primitives. Old portfolio sub-routes redirect into the workbench so bookmarks keep working.

**Tech Stack:** React 19, Vite 8, TypeScript, Tailwind 3 (`darkMode: 'class'`), Radix UI + CVA (shadcn pattern), TanStack Query v5, react-hook-form + zod, recharts, lucide-react, vitest + Testing Library. New deps: `sonner` (toasts), `@radix-ui/react-tabs`, `@radix-ui/react-dialog`.

**Finance color convention (project-wide):** 红涨绿跌 — **gains = red (`--up`), losses = green (`--down`)**.

---

## File Structure

**New files:**
- `frontend/src/components/theme-provider.tsx` — `ThemeProvider` + `useTheme()` (3-state, persisted).
- `frontend/src/components/ThemeToggle.tsx` — cycling system→light→dark button.
- `frontend/src/components/ui/skeleton.tsx` — loading placeholder.
- `frontend/src/components/ui/tabs.tsx` — Radix Tabs wrappers.
- `frontend/src/components/ui/sheet.tsx` — Radix Dialog-based slide-in drawer.
- `frontend/src/components/Delta.tsx` — signed value with 红涨绿跌 coloring + `gainLossClass()`.
- `frontend/src/components/states.tsx` — `EmptyState`, `ErrorState`, `PageHeader`.
- Test files alongside each (`*.test.tsx`).

**Modified files:**
- `frontend/src/index.css` — full light tokens + `.dark` block + `--up`/`--down` + markdown styles.
- `frontend/tailwind.config.js` — expose `up`/`down` colors.
- `frontend/src/test/setup.ts` — `matchMedia` polyfill for jsdom.
- `frontend/src/lib/query-client.ts` — global mutation/query error → toast.
- `frontend/src/main.tsx` — wrap app in `ThemeProvider` + mount `<Toaster>`.
- `frontend/src/layouts/AppLayout.tsx` — responsive shell (desktop sidebar + mobile topbar/drawer).
- `frontend/src/components/NotificationBell.tsx` — token colors.
- `frontend/src/pages/DashboardPage.tsx` + `DashboardPage.test.tsx` — cockpit.
- `frontend/src/pages/PortfolioDetailPage.tsx` — tabbed workbench (+ new test).
- `frontend/src/router.tsx` — redirect old sub-routes into workbench tabs.
- `frontend/src/pages/QuickAnalyzePage.tsx`, `PortfolioAnalyzePage.tsx`, `components/SourceConfigPanel.tsx`, `components/ReportPanel.tsx`, `components/HoldingsEditor.tsx` — analyze polish.
- Remaining pages (sweep): `SchedulesPage`, `ScheduleFormPage`, `ScheduleDetailPage`, `AlertsPage`, `AlertFormPage`, `AlertEventsPage`, `NotificationsPage`, `ReportsPage`, `ReportFormPage`, `ReportRunsPage`, `WatchlistsPage`, `SettingsPage`, `PortfoliosPage`, `PortfolioFormPage`, `PortfolioHistoryPage`, `PerformancePage`, `AnalysisRunDetailPage`, `SummaryCard`, `ConfigPanel`, `SourceResultsPanel`.

**Convention reminders:** Run all `npm` commands from `frontend/`. Import alias `@/` → `frontend/src/`. Tests are colocated, run with `npm run test`. Components use `forwardRef` + `cn()` per existing `ui/` files.

---

## Phase 1 — Design System Foundation

### Task 1: CSS tokens + dark mode + finance colors

**Files:**
- Modify: `frontend/src/index.css`
- Modify: `frontend/tailwind.config.js`
- Test: `frontend/tailwind.config.test.ts` (create)

- [ ] **Step 1: Write the failing test**

Create `frontend/tailwind.config.test.ts`:

```ts
import { describe, expect, it } from 'vitest'
import config from './tailwind.config.js'

describe('tailwind config', () => {
  it('exposes finance up/down semantic colors', () => {
    const colors = (config.theme?.extend?.colors ?? {}) as Record<string, unknown>
    expect(colors.up).toBe('hsl(var(--up))')
    expect(colors.down).toBe('hsl(var(--down))')
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npm run test -- tailwind.config.test.ts`
Expected: FAIL (`colors.up` is `undefined`).

- [ ] **Step 3: Add up/down to tailwind config**

In `frontend/tailwind.config.js`, inside `theme.extend.colors`, add after the `card` block:

```js
        card: {
          DEFAULT: 'hsl(var(--card))',
          foreground: 'hsl(var(--card-foreground))',
        },
        up: 'hsl(var(--up))',
        down: 'hsl(var(--down))',
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd frontend && npm run test -- tailwind.config.test.ts`
Expected: PASS.

- [ ] **Step 5: Update index.css tokens (light primary → indigo, add up/down, add .dark, markdown styles)**

Replace the contents of `frontend/src/index.css` with:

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
    --primary: 243.4 75.4% 58.6%;        /* indigo-600 */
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
    --ring: 243.4 75.4% 58.6%;
    --up: 0 72.2% 50.6%;                 /* red-600 — 涨 */
    --down: 142.1 70.6% 35.3%;           /* green-700 — 跌 */
    --radius: 0.5rem;
  }

  .dark {
    --background: 222.2 84% 4.9%;
    --foreground: 210 40% 98%;
    --card: 222.2 47% 8%;
    --card-foreground: 210 40% 98%;
    --popover: 222.2 47% 8%;
    --popover-foreground: 210 40% 98%;
    --primary: 217.2 91.2% 59.8%;
    --primary-foreground: 222.2 47.4% 11.2%;
    --secondary: 217.2 32.6% 17.5%;
    --secondary-foreground: 210 40% 98%;
    --muted: 217.2 32.6% 17.5%;
    --muted-foreground: 215 20.2% 65.1%;
    --accent: 217.2 32.6% 17.5%;
    --accent-foreground: 210 40% 98%;
    --destructive: 0 62.8% 40%;
    --destructive-foreground: 210 40% 98%;
    --border: 217.2 32.6% 17.5%;
    --input: 217.2 32.6% 17.5%;
    --ring: 224.3 76.3% 60%;
    --up: 0 84% 62%;                     /* brighter red for dark bg */
    --down: 142 64% 52%;                 /* brighter green for dark bg */
  }
}

@layer base {
  * { @apply border-border; }
  body { @apply bg-background text-foreground; }
}

@layer components {
  /* Markdown report typography (used by ReportPanel) */
  .markdown { @apply text-sm leading-relaxed text-foreground; }
  .markdown h1 { @apply mb-3 mt-4 text-xl font-bold; }
  .markdown h2 { @apply mb-2 mt-4 text-lg font-semibold; }
  .markdown h3 { @apply mb-2 mt-3 text-base font-semibold; }
  .markdown p { @apply my-2; }
  .markdown ul { @apply my-2 list-disc pl-5; }
  .markdown ol { @apply my-2 list-decimal pl-5; }
  .markdown li { @apply my-1; }
  .markdown table { @apply my-3 w-full border-collapse text-sm; }
  .markdown th, .markdown td { @apply border border-border px-2 py-1 text-left; }
  .markdown code { @apply rounded bg-muted px-1 py-0.5 text-xs; }
  .markdown a { @apply text-primary underline-offset-4 hover:underline; }
  .markdown blockquote { @apply border-l-2 border-border pl-3 text-muted-foreground; }
}
```

- [ ] **Step 6: Verify build still compiles**

Run: `cd frontend && npm run build`
Expected: build succeeds (tokens are CSS-only; no TS impact).

- [ ] **Step 7: Commit**

```bash
git add frontend/src/index.css frontend/tailwind.config.js frontend/tailwind.config.test.ts
git commit -m "feat(ui): design tokens, dark-mode palette, finance up/down colors, markdown styles"
```

---

### Task 2: matchMedia polyfill for jsdom

**Files:**
- Modify: `frontend/src/test/setup.ts`

- [ ] **Step 1: Add the polyfill**

Replace `frontend/src/test/setup.ts` with:

```ts
import '@testing-library/jest-dom/vitest'
import { vi } from 'vitest'

// jsdom does not implement matchMedia; ThemeProvider and any responsive code need it.
if (!window.matchMedia) {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    addListener: vi.fn(),
    removeListener: vi.fn(),
    dispatchEvent: vi.fn(),
  }))
}
```

- [ ] **Step 2: Verify existing tests still pass**

Run: `cd frontend && npm run test`
Expected: all existing tests PASS (no regressions).

- [ ] **Step 3: Commit**

```bash
git add frontend/src/test/setup.ts
git commit -m "test(ui): polyfill matchMedia in jsdom setup"
```

---

### Task 3: ThemeProvider + useTheme

**Files:**
- Create: `frontend/src/components/theme-provider.tsx`
- Test: `frontend/src/components/theme-provider.test.tsx`

- [ ] **Step 1: Write the failing test**

Create `frontend/src/components/theme-provider.test.tsx`:

```tsx
import { describe, expect, it, beforeEach } from 'vitest'
import { render, screen, act, cleanup } from '@testing-library/react'
import { ThemeProvider, useTheme } from './theme-provider'

function Probe() {
  const { theme, resolvedTheme, setTheme } = useTheme()
  return (
    <div>
      <span data-testid="theme">{theme}</span>
      <span data-testid="resolved">{resolvedTheme}</span>
      <button onClick={() => setTheme('dark')}>dark</button>
      <button onClick={() => setTheme('light')}>light</button>
    </div>
  )
}

describe('ThemeProvider', () => {
  beforeEach(() => {
    cleanup()
    localStorage.clear()
    document.documentElement.classList.remove('dark')
  })

  it('defaults to system and resolves to light when system is not dark', () => {
    render(<ThemeProvider><Probe /></ThemeProvider>)
    expect(screen.getByTestId('theme').textContent).toBe('system')
    expect(screen.getByTestId('resolved').textContent).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
  })

  it('applies .dark class and persists when set to dark', () => {
    render(<ThemeProvider><Probe /></ThemeProvider>)
    act(() => { screen.getByText('dark').click() })
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(localStorage.getItem('theme')).toBe('dark')
    expect(screen.getByTestId('resolved').textContent).toBe('dark')
  })

  it('reads persisted theme on mount', () => {
    localStorage.setItem('theme', 'dark')
    render(<ThemeProvider><Probe /></ThemeProvider>)
    expect(screen.getByTestId('theme').textContent).toBe('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npm run test -- theme-provider`
Expected: FAIL (module not found).

- [ ] **Step 3: Implement ThemeProvider**

Create `frontend/src/components/theme-provider.tsx`:

```tsx
import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'

export type Theme = 'system' | 'light' | 'dark'
type ResolvedTheme = 'light' | 'dark'

type ThemeContextValue = {
  theme: Theme
  resolvedTheme: ResolvedTheme
  setTheme: (theme: Theme) => void
}

const STORAGE_KEY = 'theme'
const ThemeContext = createContext<ThemeContextValue | null>(null)

function readStored(): Theme {
  const v = typeof localStorage !== 'undefined' ? localStorage.getItem(STORAGE_KEY) : null
  return v === 'light' || v === 'dark' || v === 'system' ? v : 'system'
}

function systemPrefersDark(): boolean {
  return typeof window !== 'undefined' && window.matchMedia('(prefers-color-scheme: dark)').matches
}

export function ThemeProvider({ children }: { children: React.ReactNode }) {
  const [theme, setThemeState] = useState<Theme>(() => readStored())
  const [systemDark, setSystemDark] = useState<boolean>(() => systemPrefersDark())

  // Track system preference changes while in "system" mode.
  useEffect(() => {
    const mql = window.matchMedia('(prefers-color-scheme: dark)')
    const onChange = () => setSystemDark(mql.matches)
    mql.addEventListener('change', onChange)
    return () => mql.removeEventListener('change', onChange)
  }, [])

  const resolvedTheme: ResolvedTheme = theme === 'system' ? (systemDark ? 'dark' : 'light') : theme

  // Apply the resolved theme to <html>.
  useEffect(() => {
    document.documentElement.classList.toggle('dark', resolvedTheme === 'dark')
  }, [resolvedTheme])

  const setTheme = useCallback((next: Theme) => {
    localStorage.setItem(STORAGE_KEY, next)
    setThemeState(next)
  }, [])

  const value = useMemo(() => ({ theme, resolvedTheme, setTheme }), [theme, resolvedTheme, setTheme])
  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>
}

export function useTheme(): ThemeContextValue {
  const ctx = useContext(ThemeContext)
  if (!ctx) throw new Error('useTheme must be used within ThemeProvider')
  return ctx
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd frontend && npm run test -- theme-provider`
Expected: PASS (3 tests).

- [ ] **Step 5: Commit**

```bash
git add frontend/src/components/theme-provider.tsx frontend/src/components/theme-provider.test.tsx
git commit -m "feat(ui): ThemeProvider with system/light/dark + persistence"
```

---

### Task 4: ThemeToggle button

**Files:**
- Create: `frontend/src/components/ThemeToggle.tsx`
- Test: `frontend/src/components/ThemeToggle.test.tsx`

> Note: We use a single cycling icon button (system → light → dark → system) instead of a dropdown menu — fewer deps, fully keyboard/touch friendly. (DropdownMenu primitive was dropped per YAGNI.)

- [ ] **Step 1: Write the failing test**

Create `frontend/src/components/ThemeToggle.test.tsx`:

```tsx
import { describe, expect, it, beforeEach } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { ThemeProvider } from './theme-provider'
import { ThemeToggle } from './ThemeToggle'

describe('ThemeToggle', () => {
  beforeEach(() => { cleanup(); localStorage.clear(); document.documentElement.classList.remove('dark') })

  it('cycles system → light → dark and persists', async () => {
    const user = userEvent.setup()
    render(<ThemeProvider><ThemeToggle /></ThemeProvider>)
    const btn = screen.getByRole('button', { name: /主题/ })
    await user.click(btn)
    expect(localStorage.getItem('theme')).toBe('light')
    await user.click(btn)
    expect(localStorage.getItem('theme')).toBe('dark')
    await user.click(btn)
    expect(localStorage.getItem('theme')).toBe('system')
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npm run test -- ThemeToggle`
Expected: FAIL (module not found).

- [ ] **Step 3: Implement ThemeToggle**

Create `frontend/src/components/ThemeToggle.tsx`:

```tsx
import { Monitor, Moon, Sun } from 'lucide-react'
import { cn } from '@/lib/utils'
import { useTheme, type Theme } from './theme-provider'

const ORDER: Theme[] = ['system', 'light', 'dark']
const LABEL: Record<Theme, string> = { system: '跟随系统', light: '浅色', dark: '深色' }

export function ThemeToggle({ className }: { className?: string }) {
  const { theme, setTheme } = useTheme()
  const next = ORDER[(ORDER.indexOf(theme) + 1) % ORDER.length]
  const Icon = theme === 'system' ? Monitor : theme === 'light' ? Sun : Moon
  return (
    <button
      type="button"
      onClick={() => setTheme(next)}
      aria-label={`主题：${LABEL[theme]}（点击切换为${LABEL[next]}）`}
      title={`主题：${LABEL[theme]}`}
      className={cn('inline-flex h-9 w-9 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-accent-foreground', className)}
    >
      <Icon className="h-5 w-5" />
    </button>
  )
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd frontend && npm run test -- ThemeToggle`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/components/ThemeToggle.tsx frontend/src/components/ThemeToggle.test.tsx
git commit -m "feat(ui): ThemeToggle cycling button"
```

---

### Task 5: Install deps + Skeleton, Tabs, Sheet primitives

**Files:**
- Modify: `frontend/package.json` (via npm install)
- Create: `frontend/src/components/ui/skeleton.tsx`, `frontend/src/components/ui/tabs.tsx`, `frontend/src/components/ui/sheet.tsx`
- Test: `frontend/src/components/ui/primitives.test.tsx`

- [ ] **Step 1: Install dependencies**

Run: `cd frontend && npm install sonner @radix-ui/react-tabs @radix-ui/react-dialog`
Expected: three packages added to `dependencies`.

- [ ] **Step 2: Write the failing test**

Create `frontend/src/components/ui/primitives.test.tsx`:

```tsx
import { describe, expect, it, cleanup } from 'vitest'
import { afterEach } from 'vitest'
import { render, screen } from '@testing-library/react'
import { Skeleton } from './skeleton'
import { Tabs, TabsList, TabsTrigger, TabsContent } from './tabs'

afterEach(() => cleanup())

describe('ui primitives', () => {
  it('Skeleton renders an element with the animate-pulse class', () => {
    render(<Skeleton data-testid="sk" className="h-4 w-10" />)
    expect(screen.getByTestId('sk').className).toContain('animate-pulse')
  })

  it('Tabs shows the active tab content', () => {
    render(
      <Tabs defaultValue="a">
        <TabsList>
          <TabsTrigger value="a">A</TabsTrigger>
          <TabsTrigger value="b">B</TabsTrigger>
        </TabsList>
        <TabsContent value="a">content-a</TabsContent>
        <TabsContent value="b">content-b</TabsContent>
      </Tabs>,
    )
    expect(screen.getByText('content-a')).toBeInTheDocument()
  })
})
```

- [ ] **Step 3: Run test to verify it fails**

Run: `cd frontend && npm run test -- primitives`
Expected: FAIL (modules not found).

- [ ] **Step 4: Implement Skeleton**

Create `frontend/src/components/ui/skeleton.tsx`:

```tsx
import { cn } from '@/lib/utils'

export function Skeleton({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  return <div className={cn('animate-pulse rounded-md bg-muted', className)} {...props} />
}
```

- [ ] **Step 5: Implement Tabs**

Create `frontend/src/components/ui/tabs.tsx`:

```tsx
import * as React from 'react'
import * as TabsPrimitive from '@radix-ui/react-tabs'
import { cn } from '@/lib/utils'

export const Tabs = TabsPrimitive.Root

export const TabsList = React.forwardRef<
  React.ComponentRef<typeof TabsPrimitive.List>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.List>
>(({ className, ...props }, ref) => (
  <TabsPrimitive.List
    ref={ref}
    className={cn('inline-flex items-center gap-1 border-b border-border', className)}
    {...props}
  />
))
TabsList.displayName = 'TabsList'

export const TabsTrigger = React.forwardRef<
  React.ComponentRef<typeof TabsPrimitive.Trigger>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.Trigger>
>(({ className, ...props }, ref) => (
  <TabsPrimitive.Trigger
    ref={ref}
    className={cn(
      'inline-flex items-center whitespace-nowrap rounded-t-md px-3 py-2 text-sm font-medium text-muted-foreground transition-colors hover:text-foreground',
      'border-b-2 border-transparent -mb-px data-[state=active]:border-primary data-[state=active]:text-foreground',
      'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
      className,
    )}
    {...props}
  />
))
TabsTrigger.displayName = 'TabsTrigger'

export const TabsContent = React.forwardRef<
  React.ComponentRef<typeof TabsPrimitive.Content>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.Content>
>(({ className, ...props }, ref) => (
  <TabsPrimitive.Content ref={ref} className={cn('mt-4 focus-visible:outline-none', className)} {...props} />
))
TabsContent.displayName = 'TabsContent'
```

- [ ] **Step 6: Implement Sheet (Dialog-based drawer)**

Create `frontend/src/components/ui/sheet.tsx`:

```tsx
import * as React from 'react'
import * as DialogPrimitive from '@radix-ui/react-dialog'
import { X } from 'lucide-react'
import { cn } from '@/lib/utils'

export const Sheet = DialogPrimitive.Root
export const SheetTrigger = DialogPrimitive.Trigger
export const SheetClose = DialogPrimitive.Close
export const SheetTitle = DialogPrimitive.Title

export const SheetContent = React.forwardRef<
  React.ComponentRef<typeof DialogPrimitive.Content>,
  React.ComponentPropsWithoutRef<typeof DialogPrimitive.Content> & { title?: string }
>(({ className, children, title = '菜单', ...props }, ref) => (
  <DialogPrimitive.Portal>
    <DialogPrimitive.Overlay className="fixed inset-0 z-40 bg-black/40 data-[state=open]:animate-in data-[state=open]:fade-in" />
    <DialogPrimitive.Content
      ref={ref}
      className={cn('fixed inset-y-0 left-0 z-50 w-64 border-r border-border bg-background p-4 shadow-lg focus:outline-none', className)}
      {...props}
    >
      <DialogPrimitive.Title className="sr-only">{title}</DialogPrimitive.Title>
      <DialogPrimitive.Close className="absolute right-3 top-3 inline-flex h-8 w-8 items-center justify-center rounded-md text-muted-foreground hover:bg-accent" aria-label="关闭">
        <X className="h-4 w-4" />
      </DialogPrimitive.Close>
      {children}
    </DialogPrimitive.Content>
  </DialogPrimitive.Portal>
))
SheetContent.displayName = 'SheetContent'
```

- [ ] **Step 7: Run test to verify it passes**

Run: `cd frontend && npm run test -- primitives`
Expected: PASS (2 tests).

- [ ] **Step 8: Commit**

```bash
git add frontend/package.json frontend/package-lock.json frontend/src/components/ui/skeleton.tsx frontend/src/components/ui/tabs.tsx frontend/src/components/ui/sheet.tsx frontend/src/components/ui/primitives.test.tsx
git commit -m "feat(ui): add sonner + Skeleton/Tabs/Sheet primitives"
```

---

### Task 6: Wire ThemeProvider + Toaster + global error toasts

**Files:**
- Modify: `frontend/src/lib/query-client.ts`
- Modify: `frontend/src/main.tsx`

- [ ] **Step 1: Add global error handling to the query client**

Replace `frontend/src/lib/query-client.ts` with:

```ts
import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'

function messageOf(error: unknown): string {
  if (error && typeof error === 'object' && 'message' in error) return String((error as { message: unknown }).message)
  return '操作失败，请重试'
}

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
  queryCache: new QueryCache({
    onError: (error) => toast.error(messageOf(error)),
  }),
  mutationCache: new MutationCache({
    onError: (error) => toast.error(messageOf(error)),
  }),
})
```

- [ ] **Step 2: Wrap the app and mount Toaster**

Replace `frontend/src/main.tsx` with:

```tsx
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClientProvider } from '@tanstack/react-query'
import { RouterProvider } from 'react-router-dom'
import { Toaster } from 'sonner'
import './index.css'
import { queryClient } from '@/lib/query-client'
import { router } from '@/router'
import { ThemeProvider } from '@/components/theme-provider'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ThemeProvider>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
        <Toaster richColors closeButton position="top-right" />
      </QueryClientProvider>
    </ThemeProvider>
  </StrictMode>,
)
```

- [ ] **Step 3: Verify build + existing tests**

Run: `cd frontend && npm run build && npm run test`
Expected: build succeeds; all tests pass.

- [ ] **Step 4: Commit**

```bash
git add frontend/src/lib/query-client.ts frontend/src/main.tsx
git commit -m "feat(ui): wire ThemeProvider + sonner Toaster + global error toasts"
```

---

## Phase 2 — Shared Primitives + Global Shell

### Task 7: Delta component + gainLossClass (红涨绿跌)

**Files:**
- Create: `frontend/src/components/Delta.tsx`
- Test: `frontend/src/components/Delta.test.tsx`

- [ ] **Step 1: Write the failing test**

Create `frontend/src/components/Delta.test.tsx`:

```tsx
import { describe, expect, it, afterEach } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import { Delta, gainLossClass } from './Delta'

afterEach(() => cleanup())

describe('gainLossClass (红涨绿跌)', () => {
  it('positive → up (red) token class', () => { expect(gainLossClass(1.2)).toBe('text-up') })
  it('negative → down (green) token class', () => { expect(gainLossClass(-0.5)).toBe('text-down') })
  it('zero → muted', () => { expect(gainLossClass(0)).toBe('text-muted-foreground') })
})

describe('Delta', () => {
  it('formats a positive percent with + sign and up color', () => {
    render(<Delta value={2.3} percent />)
    const el = screen.getByText('+2.30%')
    expect(el.className).toContain('text-up')
  })
  it('formats a negative percent with down color', () => {
    render(<Delta value={-4.1} percent />)
    expect(screen.getByText('-4.10%').className).toContain('text-down')
  })
  it('renders plain numbers when not percent', () => {
    render(<Delta value={131350} />)
    expect(screen.getByText('+131,350')).toBeInTheDocument()
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npm run test -- Delta`
Expected: FAIL (module not found).

- [ ] **Step 3: Implement Delta**

Create `frontend/src/components/Delta.tsx`:

```tsx
import { cn } from '@/lib/utils'

/** 红涨绿跌: positive → red (--up), negative → green (--down), zero → muted. */
export function gainLossClass(value: number): string {
  if (value > 0) return 'text-up'
  if (value < 0) return 'text-down'
  return 'text-muted-foreground'
}

type DeltaProps = {
  value: number
  /** Render as a percentage (appends %). */
  percent?: boolean
  /** Number of fraction digits (default 2 for percent, 0 otherwise). */
  digits?: number
  /** Show a directional arrow. */
  arrow?: boolean
  className?: string
}

export function Delta({ value, percent = false, digits, arrow = false, className }: DeltaProps) {
  const fd = digits ?? (percent ? 2 : 0)
  const sign = value > 0 ? '+' : value < 0 ? '-' : ''
  const abs = Math.abs(value).toLocaleString('en-US', { minimumFractionDigits: fd, maximumFractionDigits: fd })
  const text = `${sign}${abs}${percent ? '%' : ''}`
  const arrowChar = arrow && value !== 0 ? (value > 0 ? ' ↑' : ' ↓') : ''
  return <span className={cn('font-semibold tabular-nums', gainLossClass(value), className)}>{text}{arrowChar}</span>
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd frontend && npm run test -- Delta`
Expected: PASS (6 assertions).

- [ ] **Step 5: Commit**

```bash
git add frontend/src/components/Delta.tsx frontend/src/components/Delta.test.tsx
git commit -m "feat(ui): Delta component with 红涨绿跌 coloring"
```

---

### Task 8: EmptyState, ErrorState, PageHeader

**Files:**
- Create: `frontend/src/components/states.tsx`
- Test: `frontend/src/components/states.test.tsx`

- [ ] **Step 1: Write the failing test**

Create `frontend/src/components/states.test.tsx`:

```tsx
import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { EmptyState, ErrorState, PageHeader } from './states'

afterEach(() => cleanup())

describe('states', () => {
  it('EmptyState shows title and hint', () => {
    render(<EmptyState title="暂无组合" hint="点击右上角新建" />)
    expect(screen.getByText('暂无组合')).toBeInTheDocument()
    expect(screen.getByText('点击右上角新建')).toBeInTheDocument()
  })

  it('ErrorState calls onRetry', async () => {
    const user = userEvent.setup()
    const onRetry = vi.fn()
    render(<ErrorState onRetry={onRetry} />)
    await user.click(screen.getByRole('button', { name: '重试' }))
    expect(onRetry).toHaveBeenCalledOnce()
  })

  it('PageHeader renders title and actions', () => {
    render(<PageHeader title="仪表盘" actions={<button>act</button>} />)
    expect(screen.getByText('仪表盘')).toBeInTheDocument()
    expect(screen.getByText('act')).toBeInTheDocument()
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npm run test -- states`
Expected: FAIL (module not found).

- [ ] **Step 3: Implement states**

Create `frontend/src/components/states.tsx`:

```tsx
import type { ReactNode } from 'react'
import { AlertCircle, Inbox } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

export function PageHeader({ title, subtitle, actions, className }: {
  title: string
  subtitle?: string
  actions?: ReactNode
  className?: string
}) {
  return (
    <div className={cn('flex flex-wrap items-start justify-between gap-3', className)}>
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-foreground">{title}</h1>
        {subtitle && <p className="mt-1 text-sm text-muted-foreground">{subtitle}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </div>
  )
}

export function EmptyState({ icon, title, hint, action, className }: {
  icon?: ReactNode
  title: string
  hint?: string
  action?: ReactNode
  className?: string
}) {
  return (
    <div className={cn('flex flex-col items-center justify-center rounded-lg border border-dashed border-border px-6 py-12 text-center', className)}>
      <div className="mb-3 text-muted-foreground">{icon ?? <Inbox className="h-8 w-8" />}</div>
      <p className="text-sm font-medium text-foreground">{title}</p>
      {hint && <p className="mt-1 text-sm text-muted-foreground">{hint}</p>}
      {action && <div className="mt-4">{action}</div>}
    </div>
  )
}

export function ErrorState({ title = '加载失败', hint, onRetry, className }: {
  title?: string
  hint?: string
  onRetry?: () => void
  className?: string
}) {
  return (
    <div className={cn('flex flex-col items-center justify-center rounded-lg border border-destructive/30 bg-destructive/5 px-6 py-12 text-center', className)}>
      <AlertCircle className="mb-3 h-8 w-8 text-destructive" />
      <p className="text-sm font-medium text-foreground">{title}</p>
      {hint && <p className="mt-1 text-sm text-muted-foreground">{hint}</p>}
      {onRetry && <Button variant="outline" size="sm" className="mt-4" onClick={onRetry}>重试</Button>}
    </div>
  )
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd frontend && npm run test -- states`
Expected: PASS (3 tests).

- [ ] **Step 5: Commit**

```bash
git add frontend/src/components/states.tsx frontend/src/components/states.test.tsx
git commit -m "feat(ui): EmptyState/ErrorState/PageHeader primitives"
```

---

### Task 9: Responsive AppLayout (desktop sidebar + mobile drawer)

**Files:**
- Modify: `frontend/src/layouts/AppLayout.tsx`
- Modify: `frontend/src/components/NotificationBell.tsx`
- Test: `frontend/src/layouts/AppLayout.test.tsx` (create)

- [ ] **Step 1: Token-ify NotificationBell**

Replace `frontend/src/components/NotificationBell.tsx` with:

```tsx
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Bell } from 'lucide-react'
import { unreadCount } from '@/lib/notification-api'

export function NotificationBell() {
  const { data: count } = useQuery({
    queryKey: ['unread-count'],
    queryFn: unreadCount,
    refetchInterval: 30_000,
  })
  return (
    <Link to="/notifications" className="relative inline-flex h-9 w-9 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-accent-foreground" aria-label="通知">
      <Bell className="h-5 w-5" />
      {!!count && count > 0 && (
        <span className="absolute -right-0.5 -top-0.5 inline-flex min-w-4 items-center justify-center rounded-full bg-destructive px-1 text-[10px] font-medium text-destructive-foreground">
          {count > 99 ? '99+' : count}
        </span>
      )}
    </Link>
  )
}
```

- [ ] **Step 2: Write the failing layout test**

Create `frontend/src/layouts/AppLayout.test.tsx`:

```tsx
import { describe, expect, it, afterEach } from 'vitest'
import { render, screen, cleanup, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Routes, Route } from 'react-router-dom'
import { ThemeProvider } from '@/components/theme-provider'
import { AppLayout } from './AppLayout'

function renderLayout() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <ThemeProvider>
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={['/']}>
          <Routes>
            <Route path="/" element={<AppLayout />}>
              <Route index element={<div>home-content</div>} />
            </Route>
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </ThemeProvider>,
  )
}

afterEach(() => cleanup())

describe('AppLayout', () => {
  it('renders nav and outlet', () => {
    renderLayout()
    expect(screen.getByText('home-content')).toBeInTheDocument()
    // sidebar nav present (desktop)
    expect(screen.getAllByText('仪表盘').length).toBeGreaterThan(0)
  })

  it('opens the mobile drawer from the menu button', async () => {
    const user = userEvent.setup()
    renderLayout()
    await user.click(screen.getByRole('button', { name: '打开菜单' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText('设置')).toBeInTheDocument()
  })
})
```

- [ ] **Step 3: Run test to verify it fails**

Run: `cd frontend && npm run test -- AppLayout`
Expected: FAIL (no menu button / dialog).

- [ ] **Step 4: Implement responsive AppLayout**

Replace `frontend/src/layouts/AppLayout.tsx` with:

```tsx
import { useState } from 'react'
import { NavLink, Outlet } from 'react-router-dom'
import { BellRing, Briefcase, CalendarClock, Eye, FileText, LayoutDashboard, Menu, Settings as SettingsIcon, TrendingUp } from 'lucide-react'
import { cn } from '@/lib/utils'
import { NotificationBell } from '@/components/NotificationBell'
import { ThemeToggle } from '@/components/ThemeToggle'
import { Sheet, SheetContent, SheetClose, SheetTrigger } from '@/components/ui/sheet'

const navItems = [
  { to: '/', label: '仪表盘', icon: LayoutDashboard },
  { to: '/quick-analyze', label: '快速分析', icon: TrendingUp },
  { to: '/portfolios', label: '组合', icon: Briefcase },
  { to: '/watchlists', label: '观察名单', icon: Eye },
  { to: '/schedules', label: '调度', icon: CalendarClock },
  { to: '/alerts', label: '告警', icon: BellRing },
  { to: '/reports', label: '报表', icon: FileText },
  { to: '/settings', label: '设置', icon: SettingsIcon },
]

function NavList({ onNavigate }: { onNavigate?: () => void }) {
  return (
    <nav className="flex flex-col gap-1">
      {navItems.map((item) => (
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

function Brand() {
  return (
    <div className="flex items-center gap-2 text-base font-semibold text-foreground">
      <TrendingUp className="h-5 w-5 text-primary" />
      AI 基金分析
    </div>
  )
}

export function AppLayout() {
  const [open, setOpen] = useState(false)
  return (
    <div className="flex min-h-screen bg-background text-foreground">
      {/* Desktop sidebar */}
      <aside className="hidden w-56 shrink-0 border-r border-border bg-card p-4 md:block">
        <div className="mb-6 flex items-center justify-between gap-2">
          <Brand />
          <NotificationBell />
        </div>
        <NavList />
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        {/* Mobile top bar */}
        <header className="flex items-center justify-between gap-2 border-b border-border bg-card px-4 py-3 md:hidden">
          <Sheet open={open} onOpenChange={setOpen}>
            <SheetTrigger asChild>
              <button className="inline-flex h-9 w-9 items-center justify-center rounded-md text-muted-foreground hover:bg-accent" aria-label="打开菜单">
                <Menu className="h-5 w-5" />
              </button>
            </SheetTrigger>
            <SheetContent title="导航菜单">
              <div className="mb-6 mt-1"><Brand /></div>
              <SheetClose asChild><div><NavList onNavigate={() => setOpen(false)} /></div></SheetClose>
            </SheetContent>
          </Sheet>
          <Brand />
          <div className="flex items-center gap-1">
            <ThemeToggle />
            <NotificationBell />
          </div>
        </header>

        {/* Desktop top-right utility bar */}
        <div className="hidden items-center justify-end gap-1 px-8 pt-4 md:flex">
          <ThemeToggle />
        </div>

        <main className="flex-1 px-4 py-6 md:px-8 md:pt-4">
          <div className="mx-auto max-w-6xl">
            <Outlet />
          </div>
        </main>
      </div>
    </div>
  )
}
```

- [ ] **Step 5: Run test to verify it passes**

Run: `cd frontend && npm run test -- AppLayout`
Expected: PASS (2 tests).

- [ ] **Step 6: Commit**

```bash
git add frontend/src/layouts/AppLayout.tsx frontend/src/components/NotificationBell.tsx frontend/src/layouts/AppLayout.test.tsx
git commit -m "feat(ui): responsive AppLayout with mobile drawer + theme toggle"
```

---

## Phase 3 — Three High-Frequency Flows

### Task 10: Dashboard cockpit

**Files:**
- Modify: `frontend/src/pages/DashboardPage.tsx`
- Modify: `frontend/src/pages/DashboardPage.test.tsx`

> Uses only existing `/api/dashboard/overview` data (no new endpoints). The "名义价值曲线" sparkline is deferred — `Overview` has no time series and we will not add a backend call here (kept as a follow-up). Instead the hero row surfaces the existing numeric fields with `Delta` coloring, plus a "需要关注" aggregation card.

- [ ] **Step 1: Update the test to assert the new cockpit**

Replace `frontend/src/pages/DashboardPage.test.tsx` with:

```tsx
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { DashboardPage } from './DashboardPage'

vi.mock('@/lib/dashboard-api', () => ({ getOverview: vi.fn() }))
import { getOverview } from '@/lib/dashboard-api'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter><DashboardPage /></MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('DashboardPage', () => {
  beforeEach(() => {
    vi.mocked(getOverview).mockResolvedValue({
      portfolio_count: 2, total_invested: 300, recent_analysis_count: 4,
      unread_notifications: 1,
      latest_notifications: [{ id: 'n1', title: 'AAPL 告警', severity: 'warning', created_at: '2026-06-03T00:00:00Z' }],
      active_alert_count: 1, recent_alert_events: [], upcoming_jobs: [], recent_reports: [],
    })
  })
  afterEach(() => cleanup())

  it('renders the cockpit header and key stats', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('仪表盘')).toBeInTheDocument())
    expect(screen.getByText('近 7 天分析')).toBeInTheDocument()
    expect(screen.getByText('AAPL 告警')).toBeInTheDocument()
  })

  it('shows a "需要关注" attention card with the unread count', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('需要关注')).toBeInTheDocument())
  })

  it('shows a skeleton while loading', () => {
    vi.mocked(getOverview).mockReturnValue(new Promise(() => {}))
    const { container } = renderPage()
    expect(container.querySelector('.animate-pulse')).not.toBeNull()
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npm run test -- DashboardPage`
Expected: FAIL ("需要关注" / skeleton not found).

- [ ] **Step 3: Rewrite DashboardPage as a cockpit**

Replace `frontend/src/pages/DashboardPage.tsx` with:

```tsx
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Bell, BellRing, Briefcase, CalendarClock, FileText, TrendingUp } from 'lucide-react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { PageHeader } from '@/components/states'
import { Delta } from '@/components/Delta'
import { ErrorState } from '@/components/states'
import { getOverview } from '@/lib/dashboard-api'
import { downloadUrl } from '@/lib/report-api'

function StatCard({ title, children, hint }: { title: string; children: React.ReactNode; hint?: string }) {
  return (
    <Card>
      <CardHeader className="pb-2"><CardTitle className="text-sm font-medium text-muted-foreground">{title}</CardTitle></CardHeader>
      <CardContent>
        <div className="text-2xl font-bold text-foreground">{children}</div>
        {hint && <p className="mt-1 text-xs text-muted-foreground">{hint}</p>}
      </CardContent>
    </Card>
  )
}

function DashboardSkeleton() {
  return (
    <div className="space-y-5">
      <Skeleton className="h-8 w-40" />
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-24 w-full" />)}
      </div>
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-4">
        {Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-40 w-full" />)}
      </div>
    </div>
  )
}

export function DashboardPage() {
  const { data, isLoading, isError, refetch } = useQuery({ queryKey: ['dashboard'], queryFn: getOverview })

  if (isLoading) return <DashboardSkeleton />
  if (isError || !data) return <ErrorState onRetry={() => refetch()} />

  const attention =
    data.unread_notifications + data.recent_alert_events.length + data.upcoming_jobs.length + data.recent_reports.length

  return (
    <div className="space-y-5">
      <PageHeader
        title="仪表盘"
        actions={<Button asChild><Link to="/quick-analyze"><TrendingUp className="h-4 w-4" /> 发起分析</Link></Button>}
      />

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard title="组合" hint={`总投入 ${data.total_invested.toLocaleString()}`}>{data.portfolio_count}</StatCard>
        <StatCard title="近 7 天分析" hint="次">{data.recent_analysis_count}</StatCard>
        <StatCard title="未读通知">{data.unread_notifications}</StatCard>
        <StatCard title="活跃告警" hint="条规则">{data.active_alert_count}</StatCard>
      </div>

      {/* 需要关注 */}
      <Card className={attention > 0 ? 'border-primary/40' : undefined}>
        <CardHeader className="pb-2 flex-row items-center gap-2">
          <BellRing className="h-4 w-4 text-primary" />
          <CardTitle className="text-base">需要关注</CardTitle>
        </CardHeader>
        <CardContent className="text-sm text-muted-foreground">
          {attention === 0 ? (
            <p>暂无待办，一切就绪。</p>
          ) : (
            <ul className="space-y-1">
              {data.unread_notifications > 0 && <li>· <Link className="text-primary hover:underline" to="/notifications">{data.unread_notifications} 条未读通知</Link></li>}
              {data.upcoming_jobs.length > 0 && <li>· <Link className="text-primary hover:underline" to="/schedules">{data.upcoming_jobs.length} 个即将执行的调度</Link></li>}
              {data.recent_alert_events.length > 0 && <li>· <Link className="text-primary hover:underline" to="/alert-events">{data.recent_alert_events.length} 条最近告警</Link></li>}
              {data.recent_reports.length > 0 && <li>· <Link className="text-primary hover:underline" to="/reports">{data.recent_reports.length} 份最近报表</Link></li>}
            </ul>
          )}
        </CardContent>
      </Card>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-4">
        <Card>
          <CardHeader className="flex-row items-center gap-2"><Bell className="h-4 w-4 text-muted-foreground" /><CardTitle className="text-base">最新通知</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {data.latest_notifications.length === 0 && <p className="text-muted-foreground">暂无</p>}
            {data.latest_notifications.map((n) => (
              <div key={n.id} className="border-b border-border pb-1">
                <p className="text-foreground">{n.title}</p>
                <p className="text-xs text-muted-foreground">{new Date(n.created_at).toLocaleString()}</p>
              </div>
            ))}
            <Link to="/notifications" className="text-xs text-primary hover:underline">查看全部 →</Link>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center gap-2"><BellRing className="h-4 w-4 text-muted-foreground" /><CardTitle className="text-base">最近告警</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {data.recent_alert_events.length === 0 && <p className="text-muted-foreground">暂无</p>}
            {data.recent_alert_events.map((e) => (
              <div key={e.id} className="border-b border-border pb-1">
                <p className="text-foreground">{e.message}</p>
                <p className="text-xs text-muted-foreground">{new Date(e.fired_at).toLocaleString()}</p>
              </div>
            ))}
            <Link to="/alert-events" className="text-xs text-primary hover:underline">查看全部 →</Link>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center gap-2"><CalendarClock className="h-4 w-4 text-muted-foreground" /><CardTitle className="text-base">即将执行</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {data.upcoming_jobs.length === 0 && <p className="text-muted-foreground">暂无启用的调度</p>}
            {data.upcoming_jobs.map((j) => (
              <div key={j.id} className="border-b border-border pb-1">
                <p className="text-foreground">{j.name}</p>
                <p className="text-xs text-muted-foreground"><code>{j.cron_expr}</code>{j.next_run_at ? ` · 下次 ${new Date(j.next_run_at).toLocaleString()}` : ''}</p>
              </div>
            ))}
            <Link to="/schedules" className="text-xs text-primary hover:underline">查看全部 →</Link>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center gap-2"><FileText className="h-4 w-4 text-muted-foreground" /><CardTitle className="text-base">最近报表</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {data.recent_reports.length === 0 && <p className="text-muted-foreground">暂无</p>}
            {data.recent_reports.map((r) => (
              <div key={r.id} className="flex items-center justify-between border-b border-border pb-1">
                <span className="text-foreground">{r.output_format.toUpperCase()} · {new Date(r.generated_at).toLocaleString()}</span>
                {r.status === 'completed' && <a href={downloadUrl(r.id)} className="text-xs text-primary hover:underline">下载</a>}
              </div>
            ))}
            <Link to="/reports" className="text-xs text-primary hover:underline">报表中心 →</Link>
          </CardContent>
        </Card>
      </div>

      <div className="flex gap-3">
        <Link to="/portfolios" className="inline-flex items-center gap-2 text-sm text-primary hover:underline"><Briefcase className="h-4 w-4" /> 管理组合</Link>
      </div>
    </div>
  )
}
```

> `Delta` is imported for future use of signed values; if lint flags it as unused after this task, remove the import. (It is used once `total_invested`/return fields gain sign semantics; for now the dashboard has no signed field, so **remove the `Delta` import** to keep lint clean.)

- [ ] **Step 4: Remove the unused Delta import**

Edit the import block of `DashboardPage.tsx` to drop `import { Delta } from '@/components/Delta'` (the cockpit currently shows no signed metric). Keep `PageHeader`, `ErrorState`, `Skeleton`.

- [ ] **Step 5: Run test + lint to verify they pass**

Run: `cd frontend && npm run test -- DashboardPage && npm run lint`
Expected: tests PASS (3 tests); lint clean.

- [ ] **Step 6: Commit**

```bash
git add frontend/src/pages/DashboardPage.tsx frontend/src/pages/DashboardPage.test.tsx
git commit -m "feat(dashboard): cockpit layout with attention card, skeleton, tokens"
```

---

### Task 11: Portfolio detail → tabbed workbench (+ deep-link redirects)

**Files:**
- Modify: `frontend/src/pages/PortfolioDetailPage.tsx`
- Modify: `frontend/src/router.tsx`
- Test: `frontend/src/pages/PortfolioDetailPage.test.tsx` (create)

> The workbench keeps `/portfolios/:id` as the entry and uses `?tab=` to select a tab. Tabs: 概览/持仓, 绩效, 告警, 历史. The "发起分析" action keeps its own page (`/portfolios/:id/analyze`), and a single run keeps `/portfolios/:id/runs/:runId`. Old `/history` and `/performance` routes redirect into the corresponding tab so bookmarks keep working. Each tab lazy-mounts its content (renders only when active) to avoid firing all queries at once.

- [ ] **Step 1: Write the failing test**

Create `frontend/src/pages/PortfolioDetailPage.test.tsx`:

```tsx
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Routes, Route } from 'react-router-dom'
import { PortfolioDetailPage } from './PortfolioDetailPage'

vi.mock('@/lib/portfolio-api', () => ({
  getPortfolio: vi.fn(),
  deletePortfolio: vi.fn(),
  listRuns: vi.fn().mockResolvedValue([]),
}))
vi.mock('@/lib/performance-api', () => ({ getPerformance: vi.fn().mockResolvedValue({ points: [], cumulative_return_pct: 0, max_drawdown_pct: 0, start_value: 0, end_value: 0, count: 0 }) }))
vi.mock('@/lib/alert-api', async (orig) => ({ ...(await orig() as object), listAlerts: vi.fn().mockResolvedValue([]) }))
import { getPortfolio } from '@/lib/portfolio-api'

function renderAt(path: string) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <Routes><Route path="/portfolios/:id" element={<PortfolioDetailPage />} /></Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('PortfolioDetailPage workbench', () => {
  beforeEach(() => {
    vi.mocked(getPortfolio).mockResolvedValue({
      id: 'p1', name: '核心组合', description: '长期',
      holdings: [{ code: '110011', amount: 1000 }, { code: '600519', amount: 2000 }],
    } as never)
  })
  afterEach(() => cleanup())

  it('renders portfolio name and the overview tab by default', async () => {
    renderAt('/portfolios/p1')
    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    expect(screen.getByText('110011')).toBeInTheDocument()
  })

  it('switches to the 绩效 tab', async () => {
    const user = userEvent.setup()
    renderAt('/portfolios/p1')
    await waitFor(() => expect(screen.getByText('核心组合')).toBeInTheDocument())
    await user.click(screen.getByRole('tab', { name: '绩效' }))
    await waitFor(() => expect(screen.getByRole('tab', { name: '绩效' })).toHaveAttribute('data-state', 'active'))
  })

  it('honors ?tab=history from the URL', async () => {
    renderAt('/portfolios/p1?tab=history')
    await waitFor(() => expect(screen.getByRole('tab', { name: '历史' })).toHaveAttribute('data-state', 'active'))
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npm run test -- PortfolioDetailPage`
Expected: FAIL (no tabs).

- [ ] **Step 3: Implement the workbench**

Replace `frontend/src/pages/PortfolioDetailPage.tsx` with:

```tsx
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@/components/ui/tabs'
import { Skeleton } from '@/components/ui/skeleton'
import { PageHeader, ErrorState, EmptyState } from '@/components/states'
import { Delta } from '@/components/Delta'
import { deletePortfolio, getPortfolio, listRuns } from '@/lib/portfolio-api'
import { getPerformance } from '@/lib/performance-api'
import { listAlerts, METRIC_LABELS } from '@/lib/alert-api'

const TABS = ['overview', 'performance', 'alerts', 'history'] as const
type TabKey = (typeof TABS)[number]
const TAB_LABEL: Record<TabKey, string> = { overview: '概览/持仓', performance: '绩效', alerts: '告警', history: '历史' }

function HoldingsTab({ holdings }: { holdings: { code: string; amount: number }[] }) {
  if (holdings.length === 0) return <EmptyState title="暂无持仓" hint="编辑组合以添加持仓" />
  return (
    <Card>
      <CardHeader><CardTitle>持仓 ({holdings.length})</CardTitle></CardHeader>
      <CardContent>
        <table className="w-full text-sm">
          <thead><tr className="text-left text-muted-foreground"><th className="py-1">代码</th><th className="py-1">金额</th></tr></thead>
          <tbody>
            {holdings.map((h) => (
              <tr key={h.code} className="border-t border-border"><td className="py-1.5 font-medium">{h.code}</td><td className="py-1.5">{h.amount.toLocaleString()}</td></tr>
            ))}
          </tbody>
        </table>
      </CardContent>
    </Card>
  )
}

function PerformanceTab({ id }: { id: string }) {
  const { data, isLoading, isError, refetch } = useQuery({ queryKey: ['performance', id, 'all'], queryFn: () => getPerformance(id, 'all') })
  if (isLoading) return <Skeleton className="h-40 w-full" />
  if (isError || !data) return <ErrorState onRetry={() => refetch()} />
  if (data.count === 0) return <EmptyState title="暂无绩效数据" hint="执行一次分析后即可查看" />
  return (
    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
      <Card><CardHeader className="pb-2"><CardTitle className="text-sm text-muted-foreground">累计收益</CardTitle></CardHeader><CardContent><div className="text-2xl"><Delta value={data.cumulative_return_pct} percent /></div></CardContent></Card>
      <Card><CardHeader className="pb-2"><CardTitle className="text-sm text-muted-foreground">最大回撤</CardTitle></CardHeader><CardContent><div className="text-2xl"><Delta value={-Math.abs(data.max_drawdown_pct)} percent /></div></CardContent></Card>
      <div className="sm:col-span-2"><Button asChild variant="outline"><Link to={`/portfolios/${id}/performance`}>查看完整绩效图表 →</Link></Button></div>
    </div>
  )
}

function AlertsTab({ id }: { id: string }) {
  const { data, isLoading, isError, refetch } = useQuery({ queryKey: ['alerts', id], queryFn: () => listAlerts(id) })
  if (isLoading) return <Skeleton className="h-32 w-full" />
  if (isError || !data) return <ErrorState onRetry={() => refetch()} />
  if (data.length === 0) return <EmptyState title="暂无告警规则" hint="为该组合创建价格/涨跌/回撤告警" action={<Button asChild size="sm"><Link to="/alerts/new">新建告警</Link></Button>} />
  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between"><CardTitle className="text-base">告警规则 ({data.length})</CardTitle><Button asChild size="sm" variant="outline"><Link to="/alerts">管理</Link></Button></CardHeader>
      <CardContent className="space-y-2 text-sm">
        {data.map((a) => (
          <div key={a.id} className="flex items-center justify-between border-b border-border pb-1">
            <span className="text-foreground">{a.name} · <span className="text-muted-foreground">{METRIC_LABELS[a.metric]}</span></span>
            <span className={a.enabled ? 'text-xs text-primary' : 'text-xs text-muted-foreground'}>{a.enabled ? '启用' : '停用'}</span>
          </div>
        ))}
      </CardContent>
    </Card>
  )
}

function HistoryTab({ id }: { id: string }) {
  const { data, isLoading, isError, refetch } = useQuery({ queryKey: ['runs', id], queryFn: () => listRuns(id) })
  if (isLoading) return <Skeleton className="h-32 w-full" />
  if (isError || !data) return <ErrorState onRetry={() => refetch()} />
  if (data.length === 0) return <EmptyState title="暂无分析历史" hint="发起一次分析后会记录在此" />
  return (
    <Card>
      <CardHeader><CardTitle className="text-base">分析历史 ({data.length})</CardTitle></CardHeader>
      <CardContent className="space-y-2 text-sm">
        {data.map((r) => (
          <Link key={r.id} to={`/portfolios/${id}/runs/${r.id}`} className="flex items-center justify-between border-b border-border pb-1 hover:text-primary">
            <span>{new Date(r.started_at).toLocaleString()} · {r.triggered_by}</span>
            <span className="text-xs text-muted-foreground">{r.status}</span>
          </Link>
        ))}
      </CardContent>
    </Card>
  )
}

export function PortfolioDetailPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [params, setParams] = useSearchParams()
  const tabParam = params.get('tab')
  const tab: TabKey = (TABS as readonly string[]).includes(tabParam ?? '') ? (tabParam as TabKey) : 'overview'

  const { data, isLoading, isError, refetch } = useQuery({ queryKey: ['portfolio', id], queryFn: () => getPortfolio(id!), enabled: !!id })

  const del = useMutation({
    mutationFn: () => deletePortfolio(id!),
    onSuccess: () => {
      toast.success('组合已删除')
      queryClient.invalidateQueries({ queryKey: ['portfolios'] })
      navigate('/portfolios')
    },
  })

  if (isLoading) return <div className="space-y-4"><Skeleton className="h-9 w-48" /><Skeleton className="h-40 w-full" /></div>
  if (isError || !data) return <ErrorState onRetry={() => refetch()} />

  return (
    <div className="space-y-5">
      <PageHeader
        title={data.name}
        subtitle={data.description || '无描述'}
        actions={
          <>
            <Button asChild><Link to={`/portfolios/${id}/analyze`}>＋ 发起分析</Link></Button>
            <Button asChild variant="outline"><Link to={`/portfolios/${id}/edit`}>编辑</Link></Button>
            <Button variant="destructive" onClick={() => { if (confirm('确认删除该组合及其所有历史？')) del.mutate() }}>删除</Button>
          </>
        }
      />

      <Tabs value={tab} onValueChange={(v) => setParams({ tab: v }, { replace: true })}>
        <TabsList>
          {TABS.map((t) => <TabsTrigger key={t} value={t}>{TAB_LABEL[t]}</TabsTrigger>)}
        </TabsList>
        <TabsContent value="overview"><HoldingsTab holdings={data.holdings} /></TabsContent>
        <TabsContent value="performance">{tab === 'performance' && <PerformanceTab id={id!} />}</TabsContent>
        <TabsContent value="alerts">{tab === 'alerts' && <AlertsTab id={id!} />}</TabsContent>
        <TabsContent value="history">{tab === 'history' && <HistoryTab id={id!} />}</TabsContent>
      </Tabs>
    </div>
  )
}
```

- [ ] **Step 4: Add deep-link redirects in the router**

In `frontend/src/router.tsx`, add this import near the top (after the existing react-router import):

```tsx
import { Navigate, useParams } from 'react-router-dom'
```

Add this redirect component above `export const router`:

```tsx
function RedirectToTab({ tab }: { tab: string }) {
  const { id } = useParams()
  return <Navigate to={`/portfolios/${id}?tab=${tab}`} replace />
}
```

Then change the two existing route entries:

```tsx
      { path: 'portfolios/:id/history', element: <RedirectToTab tab="history" /> },
      { path: 'portfolios/:id/performance', element: <PerformancePage /> },
```

Keep `PerformancePage` reachable for the full-chart view (linked from the 绩效 tab). Replace **only** the `history` route's element with `<RedirectToTab tab="history" />`. Leave `analyze`, `runs/:runId`, `edit` untouched.

> Note: `PortfolioHistoryPage` is no longer routed. Leave the file in place (still imported is fine) but the `history` route now redirects into the workbench. If lint flags the unused `PortfolioHistoryPage` import in `router.tsx`, remove that import line.

- [ ] **Step 5: Remove the now-unused import if lint complains**

If `npm run lint` reports `PortfolioHistoryPage` is unused in `router.tsx`, delete its import line.

- [ ] **Step 6: Run test + lint + build**

Run: `cd frontend && npm run test -- PortfolioDetailPage && npm run lint && npm run build`
Expected: tests PASS (3 tests); lint clean; build succeeds.

- [ ] **Step 7: Commit**

```bash
git add frontend/src/pages/PortfolioDetailPage.tsx frontend/src/pages/PortfolioDetailPage.test.tsx frontend/src/router.tsx
git commit -m "feat(portfolio): tabbed workbench (overview/perf/alerts/history) + deep-link redirects"
```

---

### Task 12: Analyze flow polish (collapsible sources, report typography, toasts)

**Files:**
- Modify: `frontend/src/components/ReportPanel.tsx`
- Modify: `frontend/src/components/SourceConfigPanel.tsx`
- Modify: `frontend/src/pages/QuickAnalyzePage.tsx`
- Modify: `frontend/src/pages/PortfolioAnalyzePage.tsx`

- [ ] **Step 1: Apply markdown typography in ReportPanel**

In `frontend/src/components/ReportPanel.tsx`, wrap the `<ReactMarkdown>` output in a `div.markdown` and replace hardcoded slate colors with tokens. The render branch that shows the report should be:

```tsx
<div className="markdown">
  <ReactMarkdown>{report}</ReactMarkdown>
</div>
```

Replace the empty/loading text colors: `text-slate-500` → `text-muted-foreground`, `text-slate-400` → `text-muted-foreground`, `border-slate-300`/`border-slate-200` → `border-border`, `text-slate-950` → `text-foreground`. Keep the `Loader2` spinner.

- [ ] **Step 2: Make SourceConfigPanel collapsible**

In `frontend/src/components/SourceConfigPanel.tsx`, wrap the panel body in a native `<details>` so advanced source config is collapsed by default. Replace the outer container element with:

```tsx
<details className="rounded-lg border border-border bg-card p-4">
  <summary className="cursor-pointer select-none text-sm font-medium text-foreground">信息源配置（高级）</summary>
  <div className="mt-3 space-y-3">
    {/* existing panel body unchanged */}
  </div>
</details>
```

Also replace hardcoded colors in this file: `slate-200`→`border`, `slate-950`→`foreground`, `slate-500`→`muted-foreground`, `slate-700`→`foreground/80`, `slate-300`→`input`, `slate-900`→`foreground`, `red-600`/`red-50` → `destructive`/`destructive/10` (use `text-destructive` and `bg-destructive/10`).

- [ ] **Step 3: Add success toasts + token colors in QuickAnalyzePage**

In `frontend/src/pages/QuickAnalyzePage.tsx`:
- Add `import { toast } from 'sonner'` at the top.
- When analysis completes successfully (in the `analyzePortfolio(...)` success path where `setAnalysis(result)` is called), add `toast.success('分析完成')`.
- In the catch/error branch where `setError(...)` is set, add `toast.error(getApiErrorMessage(err))` (the page already imports `getApiErrorMessage`).
- Replace hardcoded colors: `slate-950`→`foreground`, `slate-500`→`muted-foreground`, `amber-300`/`amber-50`/`amber-800` → `border-amber-300 bg-amber-50 text-amber-800` may stay for the warning callout (amber is acceptable as a fixed warning color), `indigo-600`/`indigo-700` → use the `<Button>` component or `bg-primary`/`hover:bg-primary/90`.

- [ ] **Step 4: Add success toasts + token colors in PortfolioAnalyzePage**

In `frontend/src/pages/PortfolioAnalyzePage.tsx`:
- Add `import { toast } from 'sonner'`.
- In the `useMutation` for `analyzePortfolioById`, add `onSuccess: (res) => { toast.success('分析完成'); setRunId(res.run_id) }` (merge with existing onSuccess logic — keep setting `runId`).
- In `onError`, add `toast.error(getApiErrorMessage(error))` alongside existing `setError`.
- Replace `red-600`→`text-destructive`, `slate-950`→`foreground`, `slate-500`→`muted-foreground`. Keep amber warning callout.

- [ ] **Step 5: Run tests + lint + build**

Run: `cd frontend && npm run test && npm run lint && npm run build`
Expected: all tests PASS; lint clean; build succeeds.

- [ ] **Step 6: Commit**

```bash
git add frontend/src/components/ReportPanel.tsx frontend/src/components/SourceConfigPanel.tsx frontend/src/pages/QuickAnalyzePage.tsx frontend/src/pages/PortfolioAnalyzePage.tsx
git commit -m "feat(analyze): collapsible sources, markdown typography, success/error toasts, tokens"
```

---

## Phase 4 — Sweep + Verification

### Task 13: Token + state sweep across remaining pages

> Mechanical pass: in each file below, (a) replace bare loading text `<p ...>加载中…</p>` with `<Skeleton className="h-32 w-full" />` (import from `@/components/ui/skeleton`), (b) replace bare error text `加载失败` with `<ErrorState onRetry={() => refetch()} />` (import from `@/components/states`; ensure the query destructures `refetch`), (c) replace "暂无"/empty blocks with `<EmptyState title="暂无…" />` where a list is empty, and (d) replace hardcoded colors using this mapping. Do **one file per commit** to keep diffs reviewable. Run `npm run test` after each.

**Color mapping (apply throughout):**

| Hardcoded | Token class |
|---|---|
| `text-slate-950` / `text-slate-900` | `text-foreground` |
| `text-slate-700` | `text-foreground/80` |
| `text-slate-500` / `text-slate-400` | `text-muted-foreground` |
| `bg-slate-50` | `bg-muted` |
| `bg-slate-100` (hover) | `hover:bg-accent` |
| `border-slate-100` / `border-slate-200` / `border-slate-300` | `border-border` (inputs: `border-input`) |
| `bg-slate-900 text-white` (active/badge) | `bg-primary text-primary-foreground` |
| `text-indigo-600` / `text-indigo-700` | `text-primary` |
| `bg-indigo-600 hover:bg-indigo-700` | prefer `<Button>`; else `bg-primary hover:bg-primary/90 text-primary-foreground` |
| `text-red-600` (errors) | `text-destructive` |
| `bg-red-500` (badge) | `bg-destructive` |
| gain/loss numbers (`text-red-600`/`text-emerald-600`/`text-green-600`) | use `<Delta>` or `gainLossClass()` — **红涨绿跌** |
| amber warning callouts | leave as-is (fixed semantic warning color) |

- [ ] **Step 1: Sweep list pages**

Files (one commit each): `frontend/src/pages/PortfoliosPage.tsx`, `frontend/src/pages/WatchlistsPage.tsx`, `frontend/src/pages/SchedulesPage.tsx`, `frontend/src/pages/AlertsPage.tsx`, `frontend/src/pages/AlertEventsPage.tsx`, `frontend/src/pages/NotificationsPage.tsx`, `frontend/src/pages/ReportsPage.tsx`, `frontend/src/pages/ReportRunsPage.tsx`.

For each: apply the mapping + skeleton/error/empty primitives. Run `cd frontend && npm run test` (the existing `*.test.tsx` for these pages must stay green — if a test asserts the literal text "加载中…" or "加载失败", update that test to assert the new state, e.g. query `container.querySelector('.animate-pulse')` for loading).

Commit each: `git commit -m "refactor(ui): tokens + states for <PageName>"`.

- [ ] **Step 2: Sweep form + detail pages**

Files (one commit each): `frontend/src/pages/PortfolioFormPage.tsx`, `frontend/src/pages/ScheduleFormPage.tsx`, `frontend/src/pages/ScheduleDetailPage.tsx`, `frontend/src/pages/AlertFormPage.tsx`, `frontend/src/pages/ReportFormPage.tsx`, `frontend/src/pages/SettingsPage.tsx`, `frontend/src/pages/PerformancePage.tsx`, `frontend/src/pages/AnalysisRunDetailPage.tsx`, `frontend/src/pages/PortfolioHistoryPage.tsx`.

Same mapping. In `PerformancePage.tsx`, convert the gain/loss numbers to `<Delta>` (红涨绿跌): the `cumulative_return_pct` and `max_drawdown_pct` displays currently use `red-600`/`emerald-600` — replace with `<Delta value={...} percent />` (drawdown uses `value={-Math.abs(max_drawdown_pct)}`). Verify the recharts stroke colors use `hsl(var(--up))`/`hsl(var(--down))`/`hsl(var(--primary))` instead of hardcoded hex where they represent gain/loss.

- [ ] **Step 3: Sweep shared analyze components**

Files (one commit): `frontend/src/components/ConfigPanel.tsx`, `frontend/src/components/SourceResultsPanel.tsx`, `frontend/src/components/SummaryCard.tsx`, `frontend/src/components/HoldingsEditor.tsx`. Apply the color mapping. In `SummaryCard.tsx`, the recharts pie `COLORS` hex array may stay (categorical palette, not gain/loss).

- [ ] **Step 4: Full test + lint + build gate**

Run: `cd frontend && npm run test && npm run lint && npm run build`
Expected: all PASS / clean / success.

---

### Task 14: Final verification + README note

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Frontend full gate**

Run: `cd frontend && npm run lint && npm run test && npm run build`
Expected: lint clean, all tests pass, build succeeds. Paste the summary lines as evidence.

- [ ] **Step 2: Backend regression (must be untouched)**

Run: `cd backend && go test ./...`
Expected: PASS (this change is frontend-only; confirms no accidental coupling).

- [ ] **Step 3: Manual smoke (light + dark + narrow)**

Run `./start.sh`, open http://localhost:5173 and verify:
- Toggle theme (top-right / mobile top bar) cycles 系统→浅→深; `.dark` applies; refresh preserves choice.
- Resize to ≤768px: top bar appears, hamburger opens the drawer, a nav link closes it.
- Dashboard shows skeleton then cockpit + "需要关注".
- Portfolio detail shows tabs; clicking 绩效/告警/历史 switches; old `/portfolios/:id/history` redirects into the 历史 tab.
- A create/delete action shows a success toast; a forced error shows an error toast.
- Gain numbers are **red**, loss numbers are **green** in both themes.

- [ ] **Step 4: Add a README section**

Append to `README.md` after the "报表系统 (Phase 5)" section:

```markdown
## 界面现代化 (Phase 6)

- 统一「克制专业」视觉语言：全站走 CSS 设计 token；新增**深色模式**（跟随系统 + 顶栏手动切换，选择持久化）。
- **手机/平板导航**：小屏顶栏 + 抽屉菜单（桌面端仍为侧边栏）。
- 现代状态反馈：骨架屏（加载）、空状态、错误态（带重试）、操作 toast（`sonner`）。
- 金融语义色统一为**红涨绿跌**（`<Delta>` 组件 + `--up`/`--down` token）。
- 三个高频流程重构：仪表盘（决策驾驶舱）、组合详情（标签化工作台，旧 URL 自动重定向到对应标签）、发起/快速分析（信息源可折叠、报告排版优化）。
- 纯前端改造，无后端/接口变更。
```

- [ ] **Step 5: Commit**

```bash
git add README.md
git commit -m "docs: README Phase 6 frontend modernization notes"
```

---

## Self-Review

**1. Spec coverage:**
- Calm-professional palette + token routing → Task 1, Task 13 sweep. ✓
- 红涨绿跌 semantic colors → Task 1 (tokens), Task 7 (`Delta`/`gainLossClass`), applied in Task 11/13. ✓
- Dark mode (system + manual override, persisted, settings/topbar) → Task 1 (.dark), Task 3 (provider), Task 4 (toggle), Task 9 (topbar). Note: toggle lives in top bar; spec also mentioned a Settings page control — see Gap below. 
- Mobile navigation → Task 9. ✓
- Skeleton / toast / empty / error states → Task 5, 6, 8; applied Task 10/11/12/13. ✓
- Dashboard cockpit → Task 10. ✓ (sparkline deferred — documented in task note.)
- Portfolio tabbed workbench + deep-link compat → Task 11. ✓
- Analyze/quick-analyze polish (collapsible sources, markdown, shared) → Task 12. ✓
- Tests green + new coverage → Tasks include tests; Task 14 gate. ✓
- Backend untouched → Task 14 Step 2. ✓

**2. Placeholder scan:** No "TBD/TODO". The sweep tasks (13) are intentionally pattern-based across many low-risk files with an explicit mapping table and per-file commits — concrete, not vague. ✓

**3. Type consistency:** `Theme` type shared by provider + toggle; `gainLossClass`/`Delta` names consistent between Task 7 and consumers (Task 11/13); `Overview` fields match `dashboard-api.ts`; `listAlerts(id)`, `METRIC_LABELS`, `getPerformance(id,'all')`, `listRuns(id)`, `getPortfolio(id)` match the real API signatures read from source. ✓

**Gaps found & fixed inline:**
- **Settings-page theme control:** The spec said the theme option should also appear in the Settings page. Tasks above place the toggle only in the layout. **Resolution:** treat the top-bar `ThemeToggle` as the canonical control (always reachable, including mobile); embedding the same `<ThemeToggle>` in `SettingsPage` is optional polish folded into Task 13 Step 2's SettingsPage sweep (add a "外观/主题" row rendering `<ThemeToggle />` with a label). This satisfies "记到设置里" without a backend round-trip. (Recorded here so the executor adds the row during the SettingsPage sweep.)
- **Dashboard sparkline:** `Overview` carries no time series; adding one would require a backend/endpoint change (out of scope). Deferred and documented in Task 10's note — not a silent drop.
