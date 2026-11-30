import { lazy, type ComponentType } from 'react'
import { createBrowserRouter } from 'react-router-dom'
import { AppLayout } from '@/layouts/AppLayout'
import { RequireAuth } from '@/components/RequireAuth'
import { RequireAdmin } from '@/components/RequireAdmin'
import { setUnauthorizedHandler } from '@/lib/http'
import { RedirectToTab } from '@/components/RedirectToTab'
import { RouteError } from '@/components/RouteError'
import { NotFoundPage } from '@/pages/NotFoundPage'
import { DocumentTitle } from '@/components/DocumentTitle'
// Login and the dashboard are the two first-paint targets, so they stay in the
// entry bundle; every other page is a separate chunk fetched on navigation.
import { LoginPage } from '@/pages/LoginPage'
import { DashboardPage } from '@/pages/DashboardPage'

/** Lazily load a page module that exports its component by name. */
function lazyPage(load: () => Promise<Record<string, unknown>>, name: string) {
  return lazy(async () => ({ default: (await load())[name] as ComponentType }))
}

const PerformancePage = lazyPage(() => import('@/pages/PerformancePage'), 'PerformancePage')
const QuickAnalyzePage = lazyPage(() => import('@/pages/QuickAnalyzePage'), 'QuickAnalyzePage')
const FundDiscoveryPage = lazyPage(() => import('@/pages/FundDiscoveryPage'), 'FundDiscoveryPage')
const NewsPage = lazyPage(() => import('@/pages/NewsPage'), 'NewsPage')
const SettingsPage = lazyPage(() => import('@/pages/SettingsPage'), 'SettingsPage')
const PortfoliosPage = lazyPage(() => import('@/pages/PortfoliosPage'), 'PortfoliosPage')
const PortfolioFormPage = lazyPage(() => import('@/pages/PortfolioFormPage'), 'PortfolioFormPage')
const PortfolioDetailPage = lazyPage(() => import('@/pages/PortfolioDetailPage'), 'PortfolioDetailPage')
const PortfolioAnalyzePage = lazyPage(() => import('@/pages/PortfolioAnalyzePage'), 'PortfolioAnalyzePage')
const AnalysisRunDetailPage = lazyPage(() => import('@/pages/AnalysisRunDetailPage'), 'AnalysisRunDetailPage')
const WatchlistsPage = lazyPage(() => import('@/pages/WatchlistsPage'), 'WatchlistsPage')
const SchedulesPage = lazyPage(() => import('@/pages/SchedulesPage'), 'SchedulesPage')
const ScheduleFormPage = lazyPage(() => import('@/pages/ScheduleFormPage'), 'ScheduleFormPage')
const ScheduleDetailPage = lazyPage(() => import('@/pages/ScheduleDetailPage'), 'ScheduleDetailPage')
const AlertsPage = lazyPage(() => import('@/pages/AlertsPage'), 'AlertsPage')
const AlertFormPage = lazyPage(() => import('@/pages/AlertFormPage'), 'AlertFormPage')
const AlertEventsPage = lazyPage(() => import('@/pages/AlertEventsPage'), 'AlertEventsPage')
const NotificationsPage = lazyPage(() => import('@/pages/NotificationsPage'), 'NotificationsPage')
const ReportsPage = lazyPage(() => import('@/pages/ReportsPage'), 'ReportsPage')
const ReportFormPage = lazyPage(() => import('@/pages/ReportFormPage'), 'ReportFormPage')
const ReportRunsPage = lazyPage(() => import('@/pages/ReportRunsPage'), 'ReportRunsPage')
const AccountsPage = lazyPage(() => import('@/pages/AccountsPage'), 'AccountsPage')
const LoginEventsPage = lazyPage(() => import('@/pages/LoginEventsPage'), 'LoginEventsPage')
const VerdictScorecardPage = lazyPage(() => import('@/pages/VerdictScorecardPage'), 'VerdictScorecardPage')
const SevereMoveBoardPage = lazyPage(() => import('@/pages/SevereMoveBoardPage'), 'SevereMoveBoardPage')
const AssetDetailPage = lazyPage(() => import('@/pages/AssetDetailPage'), 'AssetDetailPage')
const MorePage = lazyPage(() => import('@/mobile/MorePage'), 'MorePage')

export const router = createBrowserRouter([
  {
    path: '/login',
    element: (
      <>
        <DocumentTitle />
        <LoginPage />
      </>
    ),
    errorElement: <RouteError />,
    handle: { title: '登录' },
  },
  {
    path: '/',
    // A render error anywhere below unmounts the tree; without this the user
    // is left staring at a blank page.
    errorElement: <RouteError />,
    element: (
      <RequireAuth>
        {/* Rendered here rather than inside AppLayout: useMatches needs the
            data router, which page-level tests don't set up. */}
        <DocumentTitle />
        <AppLayout />
      </RequireAuth>
    ),
    children: [
      { index: true, element: <DashboardPage />, handle: { title: '仪表盘' } },
      { path: 'quick-analyze', element: <QuickAnalyzePage />, handle: { title: '快速分析' } },
      { path: 'fund-discovery', element: <FundDiscoveryPage />, handle: { title: '基金发现' } },
      { path: 'news', element: <NewsPage />, handle: { title: '财经资讯' } },
      { path: 'portfolios', element: <PortfoliosPage />, handle: { title: '组合' } },
      { path: 'portfolios/new', element: <PortfolioFormPage />, handle: { title: '新建组合' } },
      { path: 'portfolios/:id', element: <PortfolioDetailPage />, handle: { title: '组合详情' } },
      { path: 'portfolios/:id/edit', element: <PortfolioFormPage />, handle: { title: '编辑组合' } },
      { path: 'portfolios/:id/analyze', element: <PortfolioAnalyzePage />, handle: { title: '组合分析' } },
      { path: 'portfolios/:id/history', element: <RedirectToTab tab="history" /> },
      { path: 'portfolios/:id/performance', element: <PerformancePage />, handle: { title: '绩效' } },
      { path: 'portfolios/:id/runs/:runId', element: <AnalysisRunDetailPage />, handle: { title: '分析详情' } },
      { path: 'runs/:runId', element: <AnalysisRunDetailPage />, handle: { title: '分析详情' } },
      { path: 'verdict-scorecard', element: <VerdictScorecardPage />, handle: { title: '判断记分卡' } },
      { path: 'severe-move-board', element: <SevereMoveBoardPage />, handle: { title: '卡异动看板' } },
      { path: 'assets/:code', element: <AssetDetailPage />, handle: { title: '标的详情' } },
      { path: 'watchlists', element: <WatchlistsPage />, handle: { title: '观察名单' } },
      { path: 'schedules', element: <SchedulesPage />, handle: { title: '调度' } },
      { path: 'schedules/new', element: <ScheduleFormPage />, handle: { title: '新建调度' } },
      { path: 'schedules/:id', element: <ScheduleDetailPage />, handle: { title: '调度详情' } },
      { path: 'schedules/:id/edit', element: <ScheduleFormPage />, handle: { title: '编辑调度' } },
      { path: 'alerts', element: <AlertsPage />, handle: { title: '告警' } },
      { path: 'alerts/new', element: <AlertFormPage />, handle: { title: '新建告警' } },
      { path: 'alerts/:id/edit', element: <AlertFormPage />, handle: { title: '编辑告警' } },
      { path: 'alert-events', element: <AlertEventsPage />, handle: { title: '告警事件' } },
      { path: 'notifications', element: <NotificationsPage />, handle: { title: '通知' } },
      { path: 'reports', element: <ReportsPage />, handle: { title: '报表' } },
      { path: 'reports/new', element: <ReportFormPage />, handle: { title: '新建报表' } },
      { path: 'reports/:id/edit', element: <ReportFormPage />, handle: { title: '编辑报表' } },
      { path: 'report-runs', element: <ReportRunsPage />, handle: { title: '报表运行' } },
      { path: 'settings', element: <RequireAdmin><SettingsPage /></RequireAdmin>, handle: { title: '全局设置' } },
      { path: 'accounts', element: <RequireAdmin><AccountsPage /></RequireAdmin>, handle: { title: '账号管理' } },
      { path: 'login-events', element: <RequireAdmin><LoginEventsPage /></RequireAdmin>, handle: { title: '访问记录' } },
      // Reachable only from the phone's bottom bar; on a desktop the sidebar
      // already lists everything this page lists. Harmless to open there.
      { path: 'more', element: <MorePage />, handle: { title: '更多' } },
      // Keeps the nav around for a mistyped URL under the app shell; the
      // route-level errorElement only covers paths outside it.
      { path: '*', element: <NotFoundPage />, handle: { title: '页面不存在' } },
    ],
  },
])

// 任意请求收到 401（会话过期/失效）时跳转登录页；登录接口的 401 已在拦截器里排除。
setUnauthorizedHandler(() => {
  if (!window.location.pathname.startsWith('/login')) {
    router.navigate('/login', { replace: true })
  }
})
