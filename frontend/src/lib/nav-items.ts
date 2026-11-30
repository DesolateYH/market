import { Activity, BellRing, Briefcase, CalendarClock, Compass, Eye, FileText, Gauge, LayoutDashboard, Newspaper, Settings as SettingsIcon, Target, TrendingUp, Users } from 'lucide-react'
import type { LucideIcon } from 'lucide-react'

export type NavItem = {
  to: string
  label: string
  icon: LucideIcon
}

export type NavGroup = {
  label: string
  items: NavItem[]
}

/**
 * The nav, in two groups. Thirteen flat items is a list you read top to bottom
 * every time; the split is by what the item is about — the money, or the
 * machinery watching it — so the eye can skip half of it.
 *
 * Lives here rather than in AppLayout because the desktop sidebar and the phone's
 * "more" page both render it, and a second copy would drift the moment a page is
 * added to one and not the other.
 */
export const navGroups: NavGroup[] = [
  {
    label: '投资',
    items: [
      { to: '/', label: '仪表盘', icon: LayoutDashboard },
      { to: '/quick-analyze', label: '快速分析', icon: TrendingUp },
      { to: '/portfolios', label: '组合', icon: Briefcase },
      { to: '/fund-discovery', label: '基金发现', icon: Compass },
      { to: '/watchlists', label: '观察名单', icon: Eye },
      { to: '/severe-move-board', label: '卡异动看板', icon: Gauge },
      { to: '/news', label: '财经资讯', icon: Newspaper },
    ],
  },
  {
    label: '监控与产出',
    items: [
      { to: '/verdict-scorecard', label: '判断记分卡', icon: Target },
      { to: '/alerts', label: '告警', icon: BellRing },
      { to: '/schedules', label: '调度', icon: CalendarClock },
      { to: '/reports', label: '报表', icon: FileText },
    ],
  },
]

export const adminGroup: NavGroup = {
  label: '管理',
  items: [
    { to: '/settings', label: '全局设置', icon: SettingsIcon },
    { to: '/accounts', label: '账号管理', icon: Users },
    { to: '/login-events', label: '访问记录', icon: Activity },
  ],
}

/**
 * The four routes the phone's bottom bar owns. Everything else in `navGroups`
 * reaches the reader through `/more`, so these are the items that must NOT be
 * listed there a second time.
 */
export const BOTTOM_NAV_ROUTES = ['/', '/portfolios', '/alerts'] as const

/**
 * `navGroups` minus what the bottom bar already shows, which is what `/more`
 * lists. Derived rather than hand-written: adding a page to `navGroups` should
 * make it reachable on a phone without touching a second list.
 */
export function moreGroups(isAdmin: boolean): NavGroup[] {
  const groups = isAdmin ? [...navGroups, adminGroup] : navGroups
  return groups
    .map((g) => ({
      ...g,
      items: g.items.filter((i) => !BOTTOM_NAV_ROUTES.includes(i.to as (typeof BOTTOM_NAV_ROUTES)[number])),
    }))
    .filter((g) => g.items.length > 0)
}
