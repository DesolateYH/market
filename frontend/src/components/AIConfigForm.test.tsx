import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { AIConfigView } from '@/lib/settings-api'

const probeACPOptions = vi.fn()
vi.mock('@/lib/settings-api', () => ({
  probeACPOptions: (...args: unknown[]) => probeACPOptions(...args),
}))

import { AIConfigForm } from './AIConfigForm'

const openaiInitial: AIConfigView = {
  provider: 'openai_compatible',
  base_url: 'https://api.openai.com/v1',
  api_key: '',
  api_key_set: true,
  model_name: 'gpt-4o-mini',
  tushare_token: '',
  tushare_token_set: false,
  acp_config: { agent: '', command: '', args: [], cwd: '', timeout_seconds: 120, auto_approve: false, model: '', thought_level: '' },
}

const acpInitial: AIConfigView = { ...openaiInitial, provider: 'acp', acp_config: { ...openaiInitial.acp_config, agent: 'codex_cli' } }

function renderForm(initial: AIConfigView, onSave = vi.fn().mockResolvedValue(undefined)) {
  render(<AIConfigForm initial={initial} onSave={onSave} saving={false} saved={false} saveError={false} />)
  return onSave
}

describe('AIConfigForm', () => {
  afterEach(() => cleanup())
  beforeEach(() => {
    probeACPOptions.mockReset()
    probeACPOptions.mockResolvedValue([])
  })

  it('renders openai fields with masked key marker', async () => {
    renderForm(openaiInitial)
    await waitFor(() => expect(screen.getByLabelText(/API Base URL/i)).toHaveValue('https://api.openai.com/v1'))
    expect(screen.getByLabelText(/Model Name/i)).toHaveValue('gpt-4o-mini')
    expect(screen.getByText(/\(已配置\)/)).toBeInTheDocument()
  })

  it('submits ACP config for Codex CLI', async () => {
    const user = userEvent.setup()
    const onSave = renderForm(openaiInitial)
    await user.selectOptions(screen.getByLabelText('AI Provider'), 'acp')
    await user.selectOptions(screen.getByLabelText('ACP Agent'), 'codex_cli')
    await user.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() =>
      expect(onSave).toHaveBeenCalledWith(
        expect.objectContaining({
          provider: 'acp',
          acp_config: expect.objectContaining({ agent: 'codex_cli' }),
        }),
      ),
    )
  })

  it('shows custom ACP fields only for custom agent', async () => {
    const user = userEvent.setup()
    renderForm(openaiInitial)
    await user.selectOptions(screen.getByLabelText('AI Provider'), 'acp')
    expect(screen.queryByLabelText('ACP Command')).not.toBeInTheDocument()
    await user.selectOptions(screen.getByLabelText('ACP Agent'), 'custom')
    expect(screen.getByLabelText('ACP Command')).toBeInTheDocument()
  })

  // The preset agents are the ones that actually hit the ceiling in production,
  // and hiding this field is why raising it needed a redeploy every time.
  it('lets preset agents set the timeout too', async () => {
    const user = userEvent.setup()
    const onSave = renderForm(openaiInitial)
    await user.selectOptions(screen.getByLabelText('AI Provider'), 'acp')
    await user.selectOptions(screen.getByLabelText('ACP Agent'), 'claude_code_cli')

    const timeout = screen.getByLabelText('Timeout Seconds')
    await user.clear(timeout)
    await user.type(timeout, '1200')
    await user.click(screen.getByRole('button', { name: '保存' }))

    await waitFor(() =>
      expect(onSave).toHaveBeenCalledWith(
        expect.objectContaining({
          acp_config: expect.objectContaining({ agent: 'claude_code_cli', timeout_seconds: 1200 }),
        }),
      ),
    )
  })

  it('auto-probes on mount for an ACP agent and renders options', async () => {
    probeACPOptions.mockResolvedValue([
      { id: 'model', category: 'model', name: 'Model', current_value: 'gpt-5', values: [{ id: 'gpt-5', name: 'GPT-5' }, { id: 'o3', name: 'O3' }] },
    ])
    renderForm(acpInitial)
    await waitFor(() => expect(probeACPOptions).toHaveBeenCalledWith({ agent: 'codex_cli', command: '', args: [], cwd: '' }))
    expect(await screen.findByRole('option', { name: 'O3' })).toBeInTheDocument()
  })

  // claude-agent-acp advertises aliases (sonnet/haiku) but accepts full model ids,
  // so a config saved as claude-sonnet-5 is valid yet absent from the probe. Drop it
  // from the list and the select renders blank — the next save silently clears a
  // model the user never touched.
  it('keeps a saved model that the agent no longer advertises', async () => {
    probeACPOptions.mockResolvedValue([
      { id: 'model', category: 'model', name: 'Model', current_value: 'default', values: [{ id: 'default', name: 'Default' }, { id: 'sonnet', name: 'Sonnet' }] },
    ])
    const onSave = renderForm({
      ...acpInitial,
      acp_config: { ...acpInitial.acp_config, agent: 'claude_code_cli', model: 'claude-sonnet-5' },
    })
    expect(await screen.findByRole('option', { name: /claude-sonnet-5/ })).toBeInTheDocument()
    expect(screen.getByLabelText('Model')).toHaveValue('claude-sonnet-5')

    await userEvent.setup().click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() =>
      expect(onSave).toHaveBeenCalledWith(
        expect.objectContaining({ acp_config: expect.objectContaining({ model: 'claude-sonnet-5' }) }),
      ),
    )
  })

  /**
   * 填错 base_url 点保存 is the everyday way this form fails, and handleSubmit
   * swallows the submit when it does: onSave never runs, so FormStatus stays
   * blank and nothing moves except a red line the reader may not be looking at.
   * That line was a bare paragraph with no role, so a screen reader got the same
   * nothing as a button that does not work.
   */
  it('announces why 保存 was rejected, from a region that predates the rejection', async () => {
    const user = userEvent.setup()
    const onSave = renderForm(openaiInitial)
    const before = screen.getAllByRole('alert').length
    expect(before).toBeGreaterThan(0)

    const baseURL = screen.getByLabelText(/API Base URL/i)
    await user.clear(baseURL)
    await user.type(baseURL, 'not-a-url')
    await user.click(screen.getByRole('button', { name: '保存' }))

    const message = await screen.findByText('请输入有效的 URL')
    expect(message.closest('[role="alert"]')).not.toBeNull()
    // Same regions, now with text in one of them — a region that appears
    // together with its message is announced by nothing.
    expect(screen.getAllByRole('alert')).toHaveLength(before)
    expect(onSave).not.toHaveBeenCalled()
  })

  it('keeps a live region mounted so 已保存 is announced', async () => {
    const { rerender } = render(
      <AIConfigForm initial={openaiInitial} onSave={vi.fn()} saving={false} saved={false} saveError={false} />,
    )
    const region = screen.getByRole('status')
    expect(region).toBeEmptyDOMElement()
    rerender(<AIConfigForm initial={openaiInitial} onSave={vi.fn()} saving={false} saved saveError={false} />)
    expect(screen.getByRole('status')).toHaveTextContent('已保存')
  })

  it('re-probes when 重新探测 is clicked', async () => {
    probeACPOptions.mockResolvedValue([])
    renderForm(acpInitial)
    const btn = await screen.findByRole('button', { name: '重新探测' })
    await waitFor(() => expect(probeACPOptions).toHaveBeenCalledTimes(1))
    fireEvent.click(btn)
    await waitFor(() => expect(probeACPOptions).toHaveBeenCalledTimes(2))
  })
})
