import { NavLink, Outlet } from 'react-router-dom'
import { BellRing, Briefcase, CalendarClock, Eye, FileText, LayoutDashboard, Settings as SettingsIcon, TrendingUp } from 'lucide-react'
import { cn } from '@/lib/utils'
import { NotificationBell } from '@/components/NotificationBell'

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

export function AppLayout() {
  return (
    <div className="flex min-h-screen bg-slate-50 text-slate-900">
      <aside className="hidden w-56 shrink-0 border-r border-slate-200 bg-white p-4 md:block">
        <div className="mb-6 flex items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-base font-semibold">
            <TrendingUp className="h-5 w-5 text-indigo-600" />
            AI 基金分析
          </div>
          <NotificationBell />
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
