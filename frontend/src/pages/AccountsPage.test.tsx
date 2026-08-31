import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, fireEvent, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { AccountsPage } from './AccountsPage'
import { withMobileViewport } from '@/test/viewport'
import * as api from '@/lib/accounts-api'
import { toast } from 'sonner'

vi.mock('@/lib/accounts-api')
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }))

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
    fireEvent.click(screen.getByRole('button', { name: 'AI 与数据源配置' }))

    await waitFor(() => expect(api.getAccountAIConfig).toHaveBeenCalledWith('a1'))
    expect(await screen.findByLabelText('AI Provider')).toBeInTheDocument()
    expect(await screen.findByLabelText(/Model Name/i)).toHaveValue('gpt-4o')
    // The TuShare token lives here too, so the drawer must not read as AI-only.
    // Two headings match: the sheet's sr-only title and the visible one.
    expect(screen.getAllByRole('heading', { name: 'AI 与数据源配置' }).length).toBeGreaterThan(0)
  })

  it('tests the account AI config and shows the model reply', async () => {
    vi.mocked(api.listAccounts).mockResolvedValue([{ id: 'a1', name: '小李', role: 'user' }])
    vi.mocked(api.getAccountAIConfig).mockResolvedValue({
      provider: 'openai_compatible', base_url: 'https://api.openai.com/v1', api_key: '', api_key_set: true,
      model_name: 'gpt-4o', tushare_token: '', tushare_token_set: false,
      acp_config: { agent: '', command: '', args: [], cwd: '', timeout_seconds: 120, auto_approve: false, model: '', thought_level: '' },
    })
    vi.mocked(api.testAccountAIConfig).mockResolvedValue({ ok: true, model: 'gpt-4o', reply: 'pong' })

    renderPage()
    await waitFor(() => expect(screen.getByText('小李')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: 'AI 与数据源配置' }))
    fireEvent.click(await screen.findByRole('button', { name: /测试连接/ }))

    await waitFor(() => expect(api.testAccountAIConfig).toHaveBeenCalledWith('a1'))
    expect(await screen.findByText(/pong/)).toBeInTheDocument()
  })

  it('shows why an AI config test failed', async () => {
    vi.mocked(api.listAccounts).mockResolvedValue([{ id: 'a1', name: '小李', role: 'user' }])
    vi.mocked(api.getAccountAIConfig).mockResolvedValue({
      provider: 'openai_compatible', base_url: '', api_key: '', api_key_set: false,
      model_name: '', tushare_token: '', tushare_token_set: false,
      acp_config: { agent: '', command: '', args: [], cwd: '', timeout_seconds: 120, auto_approve: false, model: '', thought_level: '' },
    })
    vi.mocked(api.testAccountAIConfig).mockRejectedValue(new Error('401 invalid api key'))

    renderPage()
    await waitFor(() => expect(screen.getByText('小李')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: 'AI 与数据源配置' }))
    fireEvent.click(await screen.findByRole('button', { name: /测试连接/ }))

    await waitFor(() =>
      expect(vi.mocked(toast.error)).toHaveBeenCalledWith(expect.stringContaining('401')),
    )
  })

  it('rejects a passphrase shorter than 6 chars before calling the API', async () => {
    vi.mocked(api.listAccounts).mockResolvedValue([])
    renderPage()
    fireEvent.change(screen.getByLabelText('名字'), { target: { value: '老王' } })
    fireEvent.change(screen.getByLabelText('口令'), { target: { value: '123' } })
    fireEvent.click(screen.getByRole('button', { name: '创建账号' }))
    await waitFor(() => expect(screen.getByText(/至少 6 位/)).toBeInTheDocument())
    expect(api.createAccount).not.toHaveBeenCalled()
  })

  it('shows a success toast after creating an account', async () => {
    vi.mocked(api.listAccounts).mockResolvedValue([])
    vi.mocked(api.createAccount).mockResolvedValue({ id: 'u1', name: '老王', role: 'user' })
    renderPage()
    fireEvent.change(screen.getByLabelText('名字'), { target: { value: '老王' } })
    fireEvent.change(screen.getByLabelText('口令'), { target: { value: 'secret-1' } })
    fireEvent.click(screen.getByRole('button', { name: '创建账号' }))
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('账号已创建'))
  })

  it('rejects a short reset passphrase from the prompt', async () => {
    vi.mocked(api.listAccounts).mockResolvedValue([{ id: 'a1', name: '小李', role: 'user' }])
    renderPage()
    await waitFor(() => expect(screen.getByText('小李')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '重置口令' }))
    fireEvent.change(await screen.findByLabelText('新口令'), { target: { value: '123' } })
    fireEvent.click(screen.getByRole('button', { name: '重置' }))
    await waitFor(() => expect(screen.getByText(/至少 6 位/)).toBeInTheDocument())
    expect(api.updateAccount).not.toHaveBeenCalled()
    // The rejected value stays put, which the native prompt could not do.
    expect((screen.getByLabelText('新口令') as HTMLInputElement).value).toBe('123')
  })

  it('confirms a reset with a toast instead of window.alert', async () => {
    vi.mocked(api.listAccounts).mockResolvedValue([{ id: 'a1', name: '小李', role: 'user' }])
    vi.mocked(api.updateAccount).mockResolvedValue(undefined as never)
    const alertSpy = vi.spyOn(window, 'alert').mockImplementation(() => {})
    renderPage()
    await waitFor(() => expect(screen.getByText('小李')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '重置口令' }))
    fireEvent.change(await screen.findByLabelText('新口令'), { target: { value: 'secret-9' } })
    fireEvent.click(screen.getByRole('button', { name: '重置' }))
    await waitFor(() => expect(api.updateAccount).toHaveBeenCalledWith('a1', { passphrase: 'secret-9' }))
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('口令已重置'))
    expect(alertSpy).not.toHaveBeenCalled()
  })

  it('reports a failed account list instead of showing an empty one', async () => {
    vi.mocked(api.listAccounts).mockRejectedValue(new Error('boom'))
    renderPage()
    expect(await screen.findByText(/加载失败/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '重试' })).toBeInTheDocument()
  })

  /**
   * Three full-width buttons — AI 与数据源配置 / 重置口令 / 删除 — sat in one
   * unwrapped row opposite the name. On a 390px screen that is well past the card,
   * and the third of them deletes an account and everything it owns.
   */
  describe('在手机上', () => {
    it('把每个账号的三个操作收进一个菜单', async () => {
      vi.mocked(api.listAccounts).mockResolvedValue([{ id: 'a1', name: '小李', role: 'user' }])
      await withMobileViewport(async () => {
        renderPage()
        await waitFor(() => expect(screen.getByText('小李')).toBeInTheDocument())
        // The buttons are gone from the row; one labelled trigger replaces them.
        expect(screen.queryByRole('button', { name: 'AI 与数据源配置' })).toBeNull()
        expect(screen.queryByRole('button', { name: '删除' })).toBeNull()
        expect(screen.getByRole('button', { name: '小李 的操作' })).toBeInTheDocument()
      })
    })

    // 名字 / 角色 / 口令 stacked and then a 创建账号 button: on a phone the
    // submit has to be reachable without hunting for it beside a field.
    it('新建账号表单在手机上是整宽的一列，提交按钮也整宽', async () => {
      vi.mocked(api.listAccounts).mockResolvedValue([])
      await withMobileViewport(async () => {
        renderPage()
        const submit = await screen.findByRole('button', { name: '创建账号' })
        expect(submit.className).toContain('max-md:w-full')
      })
    })
  })
})
