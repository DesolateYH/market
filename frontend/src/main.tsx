import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClientProvider } from '@tanstack/react-query'
import { RouterProvider } from 'react-router-dom'
import { Toaster } from 'sonner'
import './index.css'
import { queryClient } from '@/lib/query-client'
import { router } from '@/router'
import { ThemeProvider } from '@/components/theme-provider'
import { TaskCenterProvider } from '@/components/task-center-provider'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ThemeProvider>
      <QueryClientProvider client={queryClient}>
        <TaskCenterProvider>
          <RouterProvider router={router} />
          <Toaster richColors closeButton position="top-right" />
        </TaskCenterProvider>
      </QueryClientProvider>
    </ThemeProvider>
  </StrictMode>,
)
