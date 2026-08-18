import { Suspense, useState } from 'react'
import { NavLink, Outlet } from 'react-router-dom'
import { Activity, BellRing, Briefcase, CalendarClock, Compass, Eye, FileText, KeyRound, LayoutDashboard, LogOut, Menu, Newspaper, Search, Settings as SettingsIcon, Target, TrendingUp, Users } from 'lucide-react'
import { cn } from '@/lib/utils'
import { useAuth } from '@/components/auth-context'
import { BuildInfo } from '@/components/BuildInfo'
import { ChangePassphraseDialog } from '@/components/ChangePassphraseDialog'
import { CommandPalette } from '@/components/CommandPalette'
import { openCommandPalette } from '@/lib/command-palette-open'
import { ModelBadge } from '@/components/ModelBadge'
import { NotificationBell } from '@/components/NotificationBell'
import { TaskCenter } from '@/components/TaskCenter'
import { ThemeToggle } from '@/components/ThemeToggle'
import { Sheet, SheetContent, SheetClose, SheetTrigger } from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'

const navItems = [
  { to: '/', label: '仪表盘', icon: LayoutDashboard },
  { to: '/quick-analyze', label: '快速分析', icon: TrendingUp },
  { to: '/portfolios', label: '组合', icon: Briefcase },
  { to: '/fund-discovery', label: '基金发现', icon: Compass },
  { to: '/news', label: '财经资讯', icon: Newspaper },
  { to: '/watchlists', label: '观察名单', icon: Eye },
  { to: '/verdict-scorecard', label: '判断记分卡', icon: Target },
  { to: '/schedules', label: '调度', icon: CalendarClock },
  { to: '/alerts', label: '告警', icon: BellRing },
  { to: '/reports', label: '报表', icon: FileText },
]

function NavList({ onNavigate }: { onNavigate?: () => void }) {
  const { user } = useAuth()
  const items = [
    ...navItems,
    ...(user?.role === 'admin'
      ? [
          { to: '/settings', label: '全局设置', icon: SettingsIcon },
          { to: '/accounts', label: '账号管理', icon: Users },
          { to: '/login-events', label: '访问记录', icon: Activity },
        ]
      : []),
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

function Brand() {
  return (
    <div className="flex items-center gap-2 text-base font-semibold text-foreground">
      <TrendingUp className="h-5 w-5 text-primary" />
      AI 基金分析
    </div>
  )
}

// The palette was reachable only by ⌘K, which no part of the UI mentioned and
// no phone can produce. On the desktop bar it reads as a search field; on the
// mobile bar there is only room for the icon.
function SearchTrigger({ compact }: { compact?: boolean }) {
  if (compact) {
    return (
      <button
        type="button"
        onClick={openCommandPalette}
        aria-label="搜索"
        className="inline-flex h-9 w-9 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-accent-foreground"
      >
        <Search className="h-5 w-5" />
      </button>
    )
  }
  return (
    <button
      type="button"
      onClick={openCommandPalette}
      className="mr-auto inline-flex h-9 w-64 items-center gap-2 rounded-md border border-input bg-background px-3 text-sm text-muted-foreground hover:bg-accent hover:text-accent-foreground"
    >
      <Search className="h-4 w-4 shrink-0" />
      搜索页面或组合
      <kbd className="ml-auto rounded border border-border px-1.5 text-xs">⌘K</kbd>
    </button>
  )
}

function UserMenu({ compact }: { compact?: boolean }) {
  const { user, logout } = useAuth()
  const [pwOpen, setPwOpen] = useState(false)
  return (
    <div className="flex items-center gap-1.5">
      {!compact && user ? (
        <span className="max-w-32 truncate text-sm text-muted-foreground" title={user.name}>
          {user.name}
        </span>
      ) : null}
      <button
        type="button"
        onClick={() => setPwOpen(true)}
        className="inline-flex h-9 w-9 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-accent-foreground"
        aria-label="修改口令"
        title="修改口令"
      >
        <KeyRound className="h-4 w-4" />
      </button>
      <button
        type="button"
        onClick={() => void logout()}
        className="inline-flex h-9 w-9 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-accent-foreground"
        aria-label="退出登录"
        title="退出登录"
      >
        <LogOut className="h-4 w-4" />
      </button>
      <ChangePassphraseDialog open={pwOpen} onOpenChange={setPwOpen} />
    </div>
  )
}

export function AppLayout() {
  const [open, setOpen] = useState(false)
  return (
    <div className="flex min-h-screen bg-background text-foreground">
      {/* First focusable element in the document: the sidebar plus the utility
          bar is 16 tabs to cross before reaching any control on the page. */}
      <a
        href="#main-content"
        className="sr-only focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-50 focus:rounded-md focus:bg-primary focus:px-4 focus:py-2 focus:text-primary-foreground"
      >
        跳到主要内容
      </a>

      {/* Desktop sidebar. sticky + h-screen keeps the nav reachable on a long
          page, and gives mt-auto below a viewport to work against — without it
          the model and version lines drift to the end of the document. */}
      <aside className="sticky top-0 hidden h-screen w-56 shrink-0 flex-col overflow-y-auto border-r border-border bg-card p-4 md:flex">
        <div className="mb-6">
          <Brand />
        </div>
        <NavList />
        <div className="mt-auto pt-4">
          <ModelBadge />
          <BuildInfo />
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        {/* Mobile top bar */}
        <header className="sticky top-0 z-30 flex items-center justify-between gap-2 border-b border-border bg-card px-4 py-3 md:hidden">
          <Sheet open={open} onOpenChange={setOpen}>
            <SheetTrigger asChild>
              <button className="inline-flex h-9 w-9 items-center justify-center rounded-md text-muted-foreground hover:bg-accent" aria-label="打开菜单">
                <Menu className="h-5 w-5" />
              </button>
            </SheetTrigger>
            <SheetContent title="导航菜单">
              <div className="mb-6 mt-1"><Brand /></div>
              <SheetClose asChild><div><NavList onNavigate={() => setOpen(false)} /></div></SheetClose>
              <div className="mt-4"><BuildInfo /></div>
            </SheetContent>
          </Sheet>
          <Brand />
          <div className="flex items-center gap-1">
            <SearchTrigger compact />
            <ThemeToggle />
            <NotificationBell />
            <UserMenu compact />
          </div>
        </header>

        {/* Desktop utility bar. The bell lives here rather than in the sidebar,
            so it is in the same corner on both breakpoints. */}
        <div className="sticky top-0 z-30 hidden items-center gap-2 border-b border-border bg-background/95 px-8 py-3 backdrop-blur-sm md:flex">
          <SearchTrigger />
          <ThemeToggle />
          <NotificationBell />
          <UserMenu />
        </div>

        <main id="main-content" tabIndex={-1} className="flex-1 px-4 py-6 focus:outline-hidden md:px-8 md:pt-4">
          <div className="mx-auto max-w-6xl">
            {/* Pages are code-split; show a placeholder while a chunk loads. */}
            <Suspense fallback={<Skeleton className="h-64 w-full" />}>
              <Outlet />
            </Suspense>
          </div>
        </main>
      </div>
      <TaskCenter />
      <CommandPalette />
    </div>
  )
}
