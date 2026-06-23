import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'

vi.mock('@/components/task-center-context', () => ({
  useTaskCenter: () => ({ enqueueQuickAnalysis: vi.fn(), getTask: () => undefined }),
}))
vi.mock('@/lib/settings-api', () => ({
  fetchSettings: vi.fn().mockResolvedValue({
    ai_config: { provider: 'openai_compatible', base_url: 'http://x', api_key: 'k', model_name: 'm', tushare_token: '' },
    source_config: { market_quotes_enabled: true, information_sources: [] },
  }),
  isAIConfigReady: () => true,
}))

import { QuickAnalyzePage } from './QuickAnalyzePage'

function renderAt(path: string) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <QuickAnalyzePage />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => cleanup())

describe('QuickAnalyzePage', () => {
  it('prefills the code input from ?code=', () => {
    renderAt('/quick-analyze?code=600519')
    expect(screen.getByDisplayValue('600519')).toBeInTheDocument()
  })
  it('leaves the code input empty without a query param', () => {
    renderAt('/quick-analyze')
    expect(screen.getByPlaceholderText(/代码/)).toHaveValue('')
  })
})
