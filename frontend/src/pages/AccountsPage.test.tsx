import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { AccountsPage } from './AccountsPage'
import * as api from '@/lib/accounts-api'

vi.mock('@/lib/accounts-api')

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <AccountsPage />
    </QueryClientProvider>,
  )
}

describe('AccountsPage', () => {
  beforeEach(() => vi.clearAllMocks())

  it('lists accounts and creates a new one', async () => {
    vi.mocked(api.listAccounts).mockResolvedValue([
      { id: 'a1', name: '管理员', role: 'admin' },
    ])
    vi.mocked(api.createAccount).mockResolvedValue({ id: 'u1', name: '老王', role: 'user' })

    renderPage()
    await waitFor(() => expect(screen.getByText('管理员')).toBeInTheDocument())

    fireEvent.change(screen.getByLabelText('名字'), { target: { value: '老王' } })
    fireEvent.change(screen.getByLabelText('口令'), { target: { value: 'secret-1' } })
    fireEvent.click(screen.getByRole('button', { name: '创建账号' }))

    await waitFor(() =>
      expect(api.createAccount).toHaveBeenCalledWith({ name: '老王', role: 'user', passphrase: 'secret-1' }),
    )
  })
})
