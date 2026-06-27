import { createBrowserRouter } from 'react-router-dom'
import { AppLayout } from '@/layouts/AppLayout'
import { RequireAuth } from '@/components/RequireAuth'
import { RequireAdmin } from '@/components/RequireAdmin'
import { setUnauthorizedHandler } from '@/lib/http'
import { LoginPage } from '@/pages/LoginPage'
import { RedirectToTab } from '@/components/RedirectToTab'
import { DashboardPage } from '@/pages/DashboardPage'
import { PerformancePage } from '@/pages/PerformancePage'
import { QuickAnalyzePage } from '@/pages/QuickAnalyzePage'
import { FundDiscoveryPage } from '@/pages/FundDiscoveryPage'
import { NewsPage } from '@/pages/NewsPage'
import { SettingsPage } from '@/pages/SettingsPage'
import { PortfoliosPage } from '@/pages/PortfoliosPage'
import { PortfolioFormPage } from '@/pages/PortfolioFormPage'
import { PortfolioDetailPage } from '@/pages/PortfolioDetailPage'
import { PortfolioAnalyzePage } from '@/pages/PortfolioAnalyzePage'
import { AnalysisRunDetailPage } from '@/pages/AnalysisRunDetailPage'
import { WatchlistsPage } from '@/pages/WatchlistsPage'
import { SchedulesPage } from '@/pages/SchedulesPage'
import { ScheduleFormPage } from '@/pages/ScheduleFormPage'
import { ScheduleDetailPage } from '@/pages/ScheduleDetailPage'
import { AlertsPage } from '@/pages/AlertsPage'
import { AlertFormPage } from '@/pages/AlertFormPage'
import { AlertEventsPage } from '@/pages/AlertEventsPage'
import { NotificationsPage } from '@/pages/NotificationsPage'
import { ReportsPage } from '@/pages/ReportsPage'
import { ReportFormPage } from '@/pages/ReportFormPage'
import { ReportRunsPage } from '@/pages/ReportRunsPage'
import { AccountsPage } from '@/pages/AccountsPage'
import { LoginEventsPage } from '@/pages/LoginEventsPage'

export const router = createBrowserRouter([
  { path: '/login', element: <LoginPage /> },
  {
    path: '/',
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
