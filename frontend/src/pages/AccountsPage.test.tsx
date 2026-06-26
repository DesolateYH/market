import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, fireEvent, waitFor, cleanup } from '@testing-library/react'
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
  afterEach(() => cleanup())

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

  it('opens the AI config drawer for an account', async () => {
    vi.mocked(api.listAccounts).mockResolvedValue([{ id: 'a1', name: '小李', role: 'user' }])
    vi.mocked(api.getAccountAIConfig).mockResolvedValue({
      provider: 'openai_compatible',
      base_url: 'https://api.openai.com/v1',
      api_key: '',
      api_key_set: true,
      model_name: 'gpt-4o',
      tushare_token: '',
      tushare_token_set: false,
      acp_config: { agent: '', command: '', args: [], cwd: '', timeout_seconds: 120, auto_approve: false, model: '', thought_level: '' },
    })

    renderPage()
    await waitFor(() => expect(screen.getByText('小李')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '配置' }))

    await waitFor(() => expect(api.getAccountAIConfig).toHaveBeenCalledWith('a1'))
    expect(await screen.findByLabelText('AI Provider')).toBeInTheDocument()
    expect(await screen.findByLabelText(/Model Name/i)).toHaveValue('gpt-4o')
  })
})
