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

describe('SettingsPage (global settings only)', () => {
  afterEach(() => cleanup())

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

  it('does not render per-portfolio AI provider controls', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByLabelText('OCR Provider')).toBeInTheDocument())
    expect(screen.queryByLabelText('AI Provider')).not.toBeInTheDocument()
  })

  it('renders OCR + SMTP global config', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByLabelText('Region')).toHaveValue('ap-guangzhou'))
    expect(screen.getByLabelText('SMTP 主机')).toHaveValue('smtp.example.com')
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
})
