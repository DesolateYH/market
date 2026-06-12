import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { ThemeProvider } from '@/components/theme-provider'
import { SettingsPage } from './SettingsPage'

vi.mock('@/lib/settings-api', () => ({
  fetchSettings: vi.fn(),
  updateSettings: vi.fn(),
}))

import { fetchSettings, updateSettings } from '@/lib/settings-api'

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <ThemeProvider>
        <SettingsPage />
      </ThemeProvider>
    </QueryClientProvider>,
  )
}

describe('SettingsPage', () => {
  afterEach(() => cleanup())

  beforeEach(() => {
    vi.mocked(fetchSettings).mockResolvedValue({
      ai_config: {
        provider: 'openai_compatible',
        base_url: 'https://api.openai.com/v1',
        api_key: '',
        api_key_set: true,
        model_name: 'gpt-4o-mini',
        tushare_token: '',
        tushare_token_set: false,
        acp_config: {
          agent: '',
          command: '',
          args: [],
          cwd: '',
          timeout_seconds: 120,
          auto_approve: false,
        },
      },
      source_config: { market_quotes_enabled: true, information_sources: [] },
    })
    vi.mocked(updateSettings).mockResolvedValue()
  })

  it('renders existing values with masked secrets', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByLabelText(/API Base URL/i)).toHaveValue('https://api.openai.com/v1'))
    expect(screen.getByLabelText(/Model Name/i)).toHaveValue('gpt-4o-mini')
    expect(screen.getByText(/\(已配置\)/)).toBeInTheDocument()
    expect(screen.queryByLabelText('ACP Agent')).not.toBeInTheDocument()
    expect(screen.queryByLabelText('ACP Command')).not.toBeInTheDocument()
  })

  it('submits a partial update', async () => {
    const user = userEvent.setup()
    renderPage()
    await waitFor(() => screen.getByLabelText(/API Base URL/i))
    await user.clear(screen.getByLabelText(/Model Name/i))
    await user.type(screen.getByLabelText(/Model Name/i), 'gpt-4o')
    await user.click(screen.getByRole('button', { name: /保存/ }))
    await waitFor(() => expect(updateSettings).toHaveBeenCalledTimes(1))
    expect(vi.mocked(updateSettings).mock.calls[0][0].ai_config?.model_name).toBe('gpt-4o')
  })

  it('submits ACP provider config for Codex CLI', async () => {
    const user = userEvent.setup()
    renderPage()
    await screen.findByText('系统配置')

    await user.selectOptions(screen.getByLabelText('AI Provider'), 'acp')
    await user.selectOptions(screen.getByLabelText('ACP Agent'), 'codex_cli')
    expect(screen.queryByLabelText(/API Base URL/i)).not.toBeInTheDocument()
    expect(screen.queryByLabelText(/API Key/i)).not.toBeInTheDocument()
    expect(screen.queryByLabelText(/Model Name/i)).not.toBeInTheDocument()
    expect(screen.queryByLabelText('ACP Command')).not.toBeInTheDocument()
    expect(screen.queryByLabelText('ACP Args')).not.toBeInTheDocument()
    expect(screen.queryByLabelText('Timeout Seconds')).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '保存' }))

    await waitFor(() =>
      expect(updateSettings).toHaveBeenCalledWith({
        ai_config: expect.objectContaining({
          provider: 'acp',
          acp_config: expect.objectContaining({
            agent: 'codex_cli',
          }),
        }),
      }),
    )
  })

  it('shows custom ACP fields only when custom agent is selected', async () => {
    const user = userEvent.setup()
    renderPage()
    await screen.findByText('系统配置')

    await user.selectOptions(screen.getByLabelText('AI Provider'), 'acp')
    expect(screen.queryByLabelText('ACP Command')).not.toBeInTheDocument()

    await user.selectOptions(screen.getByLabelText('ACP Agent'), 'custom')
    expect(screen.getByLabelText('ACP Command')).toBeInTheDocument()
    expect(screen.getByLabelText('ACP Args')).toBeInTheDocument()
    expect(screen.getByLabelText('ACP CWD')).toBeInTheDocument()
    expect(screen.getByLabelText('Timeout Seconds')).toBeInTheDocument()
  })
})
