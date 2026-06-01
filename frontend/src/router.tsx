import { createBrowserRouter } from 'react-router-dom'
import { AppLayout } from '@/layouts/AppLayout'
import { QuickAnalyzePage } from '@/pages/QuickAnalyzePage'
import { SettingsPage } from '@/pages/SettingsPage'
import { PortfoliosPage } from '@/pages/PortfoliosPage'
import { PortfolioFormPage } from '@/pages/PortfolioFormPage'
import { PortfolioDetailPage } from '@/pages/PortfolioDetailPage'
import { PortfolioAnalyzePage } from '@/pages/PortfolioAnalyzePage'
import { PortfolioHistoryPage } from '@/pages/PortfolioHistoryPage'
import { AnalysisRunDetailPage } from '@/pages/AnalysisRunDetailPage'
import { WatchlistsPage } from '@/pages/WatchlistsPage'

export const router = createBrowserRouter([
  {
    path: '/',
    element: <AppLayout />,
    children: [
      { index: true, element: <QuickAnalyzePage /> },
      { path: 'portfolios', element: <PortfoliosPage /> },
      { path: 'portfolios/new', element: <PortfolioFormPage /> },
      { path: 'portfolios/:id', element: <PortfolioDetailPage /> },
      { path: 'portfolios/:id/edit', element: <PortfolioFormPage /> },
      { path: 'portfolios/:id/analyze', element: <PortfolioAnalyzePage /> },
      { path: 'portfolios/:id/history', element: <PortfolioHistoryPage /> },
      { path: 'portfolios/:id/runs/:runId', element: <AnalysisRunDetailPage /> },
      { path: 'watchlists', element: <WatchlistsPage /> },
      { path: 'settings', element: <SettingsPage /> },
    ],
  },
])
