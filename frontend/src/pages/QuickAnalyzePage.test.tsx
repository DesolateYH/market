import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, cleanup, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'

vi.mock('@/components/task-center-context', () => ({
  useTaskCenter: () => ({ enqueueQuickAnalysis: vi.fn(), getTask: () => undefined }),
}))
vi.mock('@/lib/me-api', () => ({
  getMyAIModel: vi.fn().mockResolvedValue({ provider: 'openai_compatible', model_label: 'm', ready: true }),
}))

import { QuickAnalyzePage } from './QuickAnalyzePage'
import { getMyAIModel } from '@/lib/me-api'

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

  it('does not flash the not-configured banner while the AI model is loading', () => {
    vi.mocked(getMyAIModel).mockReturnValue(new Promise(() => {}))
    renderAt('/quick-analyze')
    expect(screen.queryByText(/尚未配置 AI/)).not.toBeInTheDocument()
  })

  it('shows the not-configured banner once loading settles and AI is not ready', async () => {
    vi.mocked(getMyAIModel).mockResolvedValue({ provider: 'openai_compatible', model_label: '', ready: false })
    renderAt('/quick-analyze')
    await waitFor(() => expect(screen.getByText(/尚未配置 AI/)).toBeInTheDocument())
  })
})
