import { expect, it, vi, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'

vi.mock('@/lib/me-api', () => ({
  getMyAIModel: vi.fn().mockResolvedValue({ provider: 'acp', model_label: 'Opus 4.8（默认）', ready: true }),
}))

import { ModelBadge } from './ModelBadge'

afterEach(() => cleanup())

it('renders the current model label', async () => {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={qc}>
      <ModelBadge />
    </QueryClientProvider>,
  )
  await waitFor(() => expect(screen.getByText(/模型：Opus 4.8（默认）/)).toBeInTheDocument())
})
