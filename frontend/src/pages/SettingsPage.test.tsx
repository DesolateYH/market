import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { AxiosError, AxiosHeaders } from 'axios'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { ThemeProvider } from '@/components/theme-provider'
import { SettingsPage } from './SettingsPage'

vi.mock('@/lib/settings-api', () => ({
  fetchSettings: vi.fn(),
  updateSettings: vi.fn(),
  sendTestEmail: vi.fn(),
  testDigestAI: vi.fn(),
}))
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }))

import { fetchSettings, updateSettings, sendTestEmail } from '@/lib/settings-api'
import { toast } from 'sonner'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter>
        <ThemeProvider>
          <SettingsPage />
        </ThemeProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('SettingsPage (global settings only)', () => {
  // Clearing matters here: without it `mock.calls[0]` is whatever an earlier
  // test in this file sent, which is a trap that reads as a bug in the page.
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  beforeEach(() => {
    vi.mocked(fetchSettings).mockResolvedValue({
      source_config: { market_quotes_enabled: true, information_sources: [] },
      ocr_config: {
        provider: 'tencent_cloud',
        secret_id: '',
        secret_id_set: true,
        secret_key: '',
        secret_key_set: false,
        region: 'ap-guangzhou',
        allow_fallback: false,
      },
      smtp_config: {
        host: 'smtp.example.com',
        port: 587,
        username: 'u',
        password: '',
        password_set: true,
        from: 'a@x.com',
        to: 'me@x.com',
        enabled: true,
      },
    })
    vi.mocked(updateSettings).mockResolvedValue()
  })

  it('does not render per-account AI provider controls', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByLabelText('OCR Provider')).toBeInTheDocument())
    expect(screen.queryByLabelText('AI Provider')).not.toBeInTheDocument()
  })

  it('renders OCR + SMTP global config', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByLabelText('Region')).toHaveValue('ap-guangzhou'))
    expect(screen.getByLabelText('SMTP 主机')).toHaveValue('smtp.example.com')
  })

  it('sends a test email and reports the result', async () => {
    vi.mocked(sendTestEmail).mockResolvedValue()
    const user = userEvent.setup()
    renderPage()
    await waitFor(() => screen.getByLabelText('SMTP 主机'))
    await user.click(screen.getByRole('button', { name: /发送测试邮件/ }))
    await waitFor(() => expect(sendTestEmail).toHaveBeenCalled())
    await waitFor(() => expect(vi.mocked(toast.success)).toHaveBeenCalled())
  })

  it('surfaces why a test email failed', async () => {
    vi.mocked(sendTestEmail).mockRejectedValue(new Error('535 authentication failed'))
    const user = userEvent.setup()
    renderPage()
    await waitFor(() => screen.getByLabelText('SMTP 主机'))
    await user.click(screen.getByRole('button', { name: /发送测试邮件/ }))
    await waitFor(() =>
      expect(vi.mocked(toast.error)).toHaveBeenCalledWith(expect.stringContaining('535')),
    )
  })

  it('submits an OCR config update', async () => {
    const user = userEvent.setup()
    renderPage()
    await waitFor(() => screen.getByLabelText('Region'))
    await user.click(screen.getByRole('button', { name: /提交 OCR 配置/ }))
    await waitFor(() => expect(updateSettings).toHaveBeenCalled())
    expect(vi.mocked(updateSettings).mock.calls[0][0].ocr_config?.region).toBe('ap-guangzhou')
  })

  it('renders and submits the global digest AI config card', async () => {
    const user = userEvent.setup()
    renderPage()
    await screen.findByText('资讯解读 AI 配置')
    await user.click(screen.getByRole('button', { name: /提交解读配置/ }))
    await waitFor(() => expect(updateSettings).toHaveBeenCalled())
    const call = vi.mocked(updateSettings).mock.calls.find((c) => c[0].digest_ai_config)
    expect(call?.[0].digest_ai_config).toMatchObject({
      provider: 'openai_compatible',
      base_url: 'https://api.openai.com/v1',
      model_name: 'gpt-4o-mini',
    })
  })

  it('points at 账号管理 for the per-account AI Key / TuShare Token', async () => {
    renderPage()
    expect(await screen.findByText('AI Key 与 TuShare Token 在别处')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /前往账号管理/ })).toHaveAttribute('href', '/accounts')
  })

  it('labels every 信息源 field so it can be reached by name', async () => {
    vi.mocked(fetchSettings).mockResolvedValue({
      source_config: {
        market_quotes_enabled: true,
        information_sources: [
          { id: 'rss-1', name: '财新', type: 'rss_feed', enabled: true, url: 'https://x/rss', priority: 3, max_items: 7, timeout_seconds: 12 },
        ],
      },
    })
    renderPage()
    expect(await screen.findByLabelText('名称')).toHaveValue('财新')
    expect(screen.getByLabelText('类型')).toHaveValue('rss_feed')
    expect(screen.getByLabelText('URL')).toHaveValue('https://x/rss')
    expect(screen.getByLabelText('优先级（小=先）')).toHaveValue(3)
    expect(screen.getByLabelText('最多条数')).toHaveValue(7)
    expect(screen.getByLabelText('超时（秒）')).toHaveValue(12)
  })

  /**
   * The OCR fallback is a checkbox, and it is off until someone ticks it.
   *
   * A silent fallback is how a low-accuracy reading gets handed back as a
   * successful import: rows, names, plausible totals, and nothing on screen
   * saying the amounts came from flattened text rather than from the model
   * reading the table. The default has to be the safe one, and turning it on has
   * to be a deliberate act with the cost written next to it.
   */
  it('keeps the OCR fallback off until it is asked for, and sends the answer', async () => {
    const user = userEvent.setup()
    renderPage()
    const toggle = await screen.findByLabelText('AI 读图失败时，改用 OCR 再试一次')
    expect(toggle).not.toBeChecked()

    await user.click(toggle)
    // If this fails the form is fighting the user, not the test: a `values` prop
    // that re-syncs on every render would flip the box back under their finger.
    expect(toggle).toBeChecked()
    await user.click(screen.getByRole('button', { name: /提交 OCR 配置/ }))

    await waitFor(() => expect(updateSettings).toHaveBeenCalled())
    expect(vi.mocked(updateSettings).mock.calls[0][0].ocr_config).toMatchObject({ allow_fallback: true })
  })

  /**
   * A rejected submit that says nothing is indistinguishable from a dead button.
   *
   * 端口 is the only SMTP field zod can reject, and `handleSubmit` swallows the
   * whole submit when it does: the mutation never runs, so 提交中… / 已保存 /
   * 保存失败 all stay exactly as they were. Whatever is on screen has to name the
   * field and be announced, because focus stays on the button.
   */
  it('says why a bad SMTP port did not save', async () => {
    const user = userEvent.setup()
    renderPage()
    await waitFor(() => screen.getByLabelText('端口'))
    await user.clear(screen.getByLabelText('端口'))
    await user.click(screen.getByRole('button', { name: /提交 SMTP 配置/ }))

    // By element rather than by role: every field that can be rejected now keeps
    // its own alert region mounted and empty, so `getByRole('alert')` matches
    // several. What this test is about is that the port's message lands inside
    // one of them.
    const message = await screen.findByText(/65535/)
    expect(message.closest('[role="alert"]')).not.toBeNull()
    expect(updateSettings).not.toHaveBeenCalled()
  })

  /** getApiErrorMessage exists so nobody is shown the exception's toString. */
  it('explains a failed load without quoting the raw exception', async () => {
    const config = { headers: new AxiosHeaders() }
    const err = new AxiosError('Request failed with status code 500')
    err.config = config
    err.response = { status: 500, statusText: '', data: {}, headers: {}, config }
    vi.mocked(fetchSettings).mockRejectedValue(err)

    renderPage()
    expect(await screen.findByText('加载失败')).toBeInTheDocument()
    expect(screen.getByText(/服务器出错了（500）/)).toBeInTheDocument()
    expect(document.body.textContent).not.toMatch(/AxiosError|Request failed with status code/)
  })

  it('announces a save result from a live region that predates the save', async () => {
    const user = userEvent.setup()
    renderPage()
    await waitFor(() => screen.getByLabelText('Region'))
    // The region has to be mounted before the text lands, otherwise a screen
    // reader treats it as ordinary new content and stays silent.
    expect(screen.getAllByRole('status').length).toBeGreaterThanOrEqual(3)
    await user.click(screen.getByRole('button', { name: /提交 OCR 配置/ }))
    const saved = await screen.findByText('已保存')
    expect(saved.closest('[role="status"]')).not.toBeNull()
  })
})
