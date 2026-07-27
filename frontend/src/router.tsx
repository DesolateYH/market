import { lazy, type ComponentType } from 'react'
import { createBrowserRouter } from 'react-router-dom'
import { AppLayout } from '@/layouts/AppLayout'
import { RequireAuth } from '@/components/RequireAuth'
import { RequireAdmin } from '@/components/RequireAdmin'
import { setUnauthorizedHandler } from '@/lib/http'
import { RedirectToTab } from '@/components/RedirectToTab'
import { RouteError } from '@/components/RouteError'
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

export const router = createBrowserRouter([
  { path: '/login', element: <LoginPage />, errorElement: <RouteError /> },
  {
    path: '/',
    // A render error anywhere below unmounts the tree; without this the user
    // is left staring at a blank page.
    errorElement: <RouteError />,
    element: (
      <RequireAuth>
        <AppLayout />
      </RequireAuth>
    ),
    children: [
      { index: true, element: <DashboardPage /> },
      { path: 'quick-analyze', element: <QuickAnalyzePage /> },
      { path: 'fund-discovery', element: <FundDiscoveryPage /> },
      { path: 'news', element: <NewsPage /> },
      { path: 'portfolios', element: <PortfoliosPage /> },
      { path: 'portfolios/new', element: <PortfolioFormPage /> },
      { path: 'portfolios/:id', element: <PortfolioDetailPage /> },
      { path: 'portfolios/:id/edit', element: <PortfolioFormPage /> },
      { path: 'portfolios/:id/analyze', element: <PortfolioAnalyzePage /> },
      { path: 'portfolios/:id/history', element: <RedirectToTab tab="history" /> },
      { path: 'portfolios/:id/performance', element: <PerformancePage /> },
      { path: 'portfolios/:id/runs/:runId', element: <AnalysisRunDetailPage /> },
      { path: 'runs/:runId', element: <AnalysisRunDetailPage /> },
      { path: 'watchlists', element: <WatchlistsPage /> },
      { path: 'schedules', element: <SchedulesPage /> },
      { path: 'schedules/new', element: <ScheduleFormPage /> },
      { path: 'schedules/:id', element: <ScheduleDetailPage /> },
      { path: 'schedules/:id/edit', element: <ScheduleFormPage /> },
      { path: 'alerts', element: <AlertsPage /> },
      { path: 'alerts/new', element: <AlertFormPage /> },
      { path: 'alerts/:id/edit', element: <AlertFormPage /> },
      { path: 'alert-events', element: <AlertEventsPage /> },
      { path: 'notifications', element: <NotificationsPage /> },
      { path: 'reports', element: <ReportsPage /> },
      { path: 'reports/new', element: <ReportFormPage /> },
      { path: 'reports/:id/edit', element: <ReportFormPage /> },
      { path: 'report-runs', element: <ReportRunsPage /> },
      { path: 'settings', element: <RequireAdmin><SettingsPage /></RequireAdmin> },
      { path: 'accounts', element: <RequireAdmin><AccountsPage /></RequireAdmin> },
      { path: 'login-events', element: <RequireAdmin><LoginEventsPage /></RequireAdmin> },
    ],
  },
])

// 任意请求收到 401（会话过期/失效）时跳转登录页；登录接口的 401 已在拦截器里排除。
setUnauthorizedHandler(() => {
  if (!window.location.pathname.startsWith('/login')) {
    router.navigate('/login', { replace: true })
  }
})
