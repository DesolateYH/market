import { Suspense, useState } from 'react'
import { NavLink, Outlet } from 'react-router-dom'
import { Activity, BellRing, Briefcase, CalendarClock, Compass, Eye, FileText, KeyRound, LayoutDashboard, LogOut, Menu, Newspaper, Settings as SettingsIcon, TrendingUp, Users } from 'lucide-react'
import { cn } from '@/lib/utils'
import { useAuth } from '@/components/auth-context'
import { BuildInfo } from '@/components/BuildInfo'
import { ChangePassphraseDialog } from '@/components/ChangePassphraseDialog'
import { CommandPalette } from '@/components/CommandPalette'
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

function UserMenu({ compact }: { compact?: boolean }) {
  const { user, logout } = useAuth()
  const [pwOpen, setPwOpen] = useState(false)
  return (
    <div className="flex items-center gap-1.5">
      {!compact && user ? (
        <span className="max-w-[8rem] truncate text-sm text-muted-foreground" title={user.name}>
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
      {/* Desktop sidebar */}
      <aside className="hidden w-56 shrink-0 flex-col border-r border-border bg-card p-4 md:flex">
        <div className="mb-6 flex items-center justify-between gap-2">
          <Brand />
          <NotificationBell />
        </div>
        <NavList />
        <div className="mt-auto pt-4">
          <ModelBadge />
          <BuildInfo />
        </div>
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
              <div className="mt-4"><BuildInfo /></div>
            </SheetContent>
          </Sheet>
          <Brand />
          <div className="flex items-center gap-1">
            <ThemeToggle />
            <NotificationBell />
            <UserMenu compact />
          </div>
        </header>

        {/* Desktop top-right utility bar */}
        <div className="hidden items-center justify-end gap-2 px-8 pt-4 md:flex">
          <ThemeToggle />
          <UserMenu />
        </div>

        <main className="flex-1 px-4 py-6 md:px-8 md:pt-4">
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
