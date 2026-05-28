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
