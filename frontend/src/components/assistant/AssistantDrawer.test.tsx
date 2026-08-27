import { afterEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'

vi.mock('@/lib/assistant-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/assistant-api')>('@/lib/assistant-api')
  return { ...actual, assistantTurn: vi.fn(), assistantApply: vi.fn() }
})
vi.mock('@/lib/me-api', () => ({ getMyAIModel: vi.fn() }))
vi.mock('@/lib/portfolio-api', () => ({ listPortfolios: vi.fn(), getPortfolio: vi.fn() }))
// 抽屉现在要用任务中心，缺了它这一整个文件会抛
// useTaskCenter must be used within TaskCenterProvider。
vi.mock('@/components/task-center-context', () => ({
  useTaskCenter: () => ({ getTask: () => undefined }),
}))
vi.mock('@/components/auth-context', () => ({ useAuth: () => ({ user: { role: 'admin' }, status: 'authenticated' }) }))

import { AssistantDrawer } from './AssistantDrawer'
import { openAssistant } from '@/lib/assistant-open'
import { assistantTurn } from '@/lib/assistant-api'
import { getMyAIModel } from '@/lib/me-api'
import { withMobileViewport } from '@/test/viewport'

const mockedTurn = vi.mocked(assistantTurn)
const mockedModel = vi.mocked(getMyAIModel)

function renderDrawer(path = '/dashboard') {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <AssistantDrawer />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

async function open() {
  await act(async () => {
    openAssistant()
  })
}

describe('AssistantDrawer', () => {
  afterEach(() => {
    cleanup()
    localStorage.clear()
    mockedTurn.mockReset()
    mockedModel.mockReset()
  })

  /**
   * The reply appears as it is written.
   *
   * An ACP turn takes tens of seconds to minutes, and 「正在想…」 with nothing
   * under it for that long is indistinguishable from a hang. The mock calls
   * onDelta before resolving, which is the shape the real streaming client has.
   */
  it('renders the reply as it streams in', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    let emit: ((text: string) => void) | undefined
    let finish: ((result: { reply: string; proposals: [] }) => void) | undefined
    mockedTurn.mockImplementation((_body, _signal, onDelta) => {
      emit = onDelta
      return new Promise((resolve) => {
        finish = resolve
      })
    })
    renderDrawer()
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '哪个持仓风险最大？')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))
    await waitFor(() => expect(emit).toBeDefined())

    await act(async () => { emit!('最危险的是') })
    expect(await screen.findByText('最危险的是')).toBeTruthy()
    await act(async () => { emit!('白酒指数。') })
    expect(await screen.findByText('最危险的是白酒指数。')).toBeTruthy()

    await act(async () => { finish!({ reply: '最危险的是白酒指数。\n\n（覆盖 62%）', proposals: [] }) })

    // Exactly one copy: the streaming buffer is cleared and the landed bubble
    // takes over. Two would mean the buffer outlived the turn.
    await waitFor(() => expect(screen.getAllByText(/最危险的是白酒指数。/)).toHaveLength(1))
  })

  /**
   * The silent stretch is still silent, on purpose.
   *
   * The router call runs before the answering call and streams nothing — 41
   * seconds of it in production — and the model itself writes nothing while it
   * thinks. Streaming does not fill that; a phase hint or an elapsed timer would,
   * and neither is in this change. Pinned so the gap is a decision rather than a
   * regression nobody noticed.
   */
  it('still shows 正在想… before the first delta', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedTurn.mockImplementation(() => new Promise(() => {}))
    renderDrawer()
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '哪个持仓风险最大？')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))

    expect(await screen.findByText('正在想…')).toBeTruthy()
  })

  it('stays shut until something opens it', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    renderDrawer()
    expect(screen.queryByLabelText('跟助手说')).toBeNull()

    await open()
    expect(await screen.findByLabelText('跟助手说')).toBeTruthy()
  })

  // 当前在看哪个组合是「加进哪个组合」最好的线索，所以要跟着消息一起送上去。
  it('tells the server which book the user is looking at', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedTurn.mockResolvedValueOnce({ reply: '好', proposals: [] })
    renderDrawer('/portfolios/p1')
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '昨天买了 1000 块 110022')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))

    await waitFor(() => expect(mockedTurn).toHaveBeenCalledTimes(1))
    expect(mockedTurn.mock.calls[0][0].portfolio_id).toBe('p1')
    // 第一句话不该同时出现在 message 和 history 里。
    expect(mockedTurn.mock.calls[0][0].history).toEqual([])
  })

  // /portfolios/new 是新建表单，不是一本账。
  it('does not mistake the create form for a book', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedTurn.mockResolvedValueOnce({ reply: '好', proposals: [] })
    renderDrawer('/portfolios/new')
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '记一笔')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))

    await waitFor(() => expect(mockedTurn).toHaveBeenCalledTimes(1))
    expect(mockedTurn.mock.calls[0][0].portfolio_id).toBeUndefined()
  })

  it('renders the reply and any proposal it came with', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedTurn.mockResolvedValueOnce({
      reply: '这样理解对吗',
      proposals: [{
        kind: 'add_trade',
        summary: '我理解成：记一笔流水',
        portfolio_id: 'p1',
        trade: { code: '110022', side: 'buy', trade_date: '2026-08-19', amount: 1000 },
      }],
    })
    renderDrawer('/portfolios/p1')
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '买了 1000 块 110022')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))

    expect(await screen.findByText('这样理解对吗')).toBeTruthy()
    expect(screen.getByText('我理解成：记一笔流水')).toBeTruthy()
    expect(screen.getByRole('button', { name: '确认' })).toBeTruthy()
  })

  // provider 挂了说成「没听懂」，用户会一遍遍改措辞去修一个不在他那边的问题。
  it('says the model could not be reached, not that it did not understand', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedTurn.mockRejectedValueOnce(new Error('upstream down'))
    renderDrawer()
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '记一笔')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))

    expect(await screen.findByText(/AI 没连上/)).toBeTruthy()
    expect(screen.queryByText(/没听懂/)).toBeNull()

    mockedTurn.mockResolvedValueOnce({ reply: '好了', proposals: [] })
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByText('好了')).toBeTruthy()
    // 重试送的是原来那句话，不是一个空消息。
    expect(mockedTurn.mock.calls[1][0].message).toBe('记一笔')
  })

  /**
   * A turn can be called off, and calling it off reaches the server.
   *
   * On ACP a reply starts at forty seconds and routinely passes a minute; until
   * now the only way out was to watch it finish. The signal is what makes the
   * stop real: dropping the connection cancels the request context on the
   * server, which unwinds the model call and kills the agent subprocess with it.
   * A button that only hid the answer would leave it running and billing.
   */
  it('停止一轮对话时真的中止了请求', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    let sent: AbortSignal | undefined
    mockedTurn.mockImplementation((_body, signal) => {
      sent = signal
      return new Promise(() => {})
    })
    renderDrawer()
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '记一笔')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))

    const stop = await screen.findByRole('button', { name: '停止' })
    expect(sent?.aborted).toBe(false)
    await userEvent.click(stop)
    expect(sent?.aborted).toBe(true)
  })

  /**
   * Stopping says it stopped, and does not claim the model was unreachable.
   *
   * An abort has no response, so without its own branch it came out of
   * getApiErrorMessage as 「无法连接到服务器」 inside the red 「AI 没连上」 box —
   * a fault report for something the reader chose to do.
   */
  it('停止之后说的是「已停止」，不是 AI 没连上', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedTurn.mockImplementation(() => new Promise(() => {}))
    renderDrawer()
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '记一笔')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))
    await userEvent.click(await screen.findByRole('button', { name: '停止' }))

    expect(await screen.findByText(/已停止/)).toBeTruthy()
    expect(screen.queryByText(/AI 没连上/)).toBeNull()
    expect(screen.queryByText(/无法连接到服务器/)).toBeNull()
  })

  /**
   * Resending a stopped question must not send it twice.
   *
   * send() appends the user's line to `bubbles` before the request goes out, and
   * the history for the next turn is computed from `bubbles`. So a naive resend
   * would put the stopped question in as the message *and* as the last turn of
   * its own history — the exact shape the comment above `turn` warns about.
   * Rolling the bubble back on stop is what keeps the two apart.
   */
  it('重发被停止的问题时，不会把它同时塞进历史里', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedTurn.mockImplementationOnce(() => new Promise(() => {}))
    renderDrawer()
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '记一笔')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))
    await userEvent.click(await screen.findByRole('button', { name: '停止' }))

    mockedTurn.mockResolvedValueOnce({ reply: '好了', proposals: [] })
    await userEvent.click(await screen.findByRole('button', { name: '重新发送' }))

    expect(await screen.findByText('好了')).toBeTruthy()
    const resent = mockedTurn.mock.calls[1][0]
    expect(resent.message).toBe('记一笔')
    expect(resent.history.map((h) => h.content)).not.toContain('记一笔')
  })

  it('says so when there is no AI configured, and does not let a turn be sent', async () => {
    mockedModel.mockResolvedValue({ provider: '', model_label: '', ready: false })
    renderDrawer()
    await open()

    expect(await screen.findByText(/尚未配置 AI/)).toBeTruthy()
    expect(screen.getByRole('button', { name: '发送' })).toBeDisabled()
    expect(mockedTurn).not.toHaveBeenCalled()
  })

  it('remembers the conversation across a remount and can forget it', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedTurn.mockResolvedValueOnce({ reply: '记住了', proposals: [] })
    renderDrawer()
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '你好')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))
    expect(await screen.findByText('记住了')).toBeTruthy()

    cleanup()
    renderDrawer()
    await open()
    expect(await screen.findByText('记住了')).toBeTruthy()

    await userEvent.click(screen.getByRole('button', { name: '清空对话' }))
    expect(screen.queryByText('记住了')).toBeNull()

    cleanup()
    renderDrawer()
    await open()
    await waitFor(() => expect(screen.queryByText('记住了')).toBeNull())
  })

  describe('在手机上让开键盘', () => {
    function installViewport(height: number) {
      Object.defineProperty(window, 'visualViewport', {
        configurable: true,
        writable: true,
        value: { height, addEventListener: vi.fn(), removeEventListener: vi.fn() },
      })
    }

    afterEach(() => {
      // @ts-expect-error jsdom has none of its own to restore.
      delete window.visualViewport
    })

    /**
     * `inset-y-0` pins the panel to the LAYOUT viewport, which the soft keyboard
     * does not shrink — so the text field and the send button, i.e. everything
     * this drawer is opened to use, sat underneath the keys. jsdom applies no
     * stylesheet, so what is asserted is the height the panel is given.
     */
    it('把面板高度按可视视口来定，键盘弹起时输入框还在上面', async () => {
      installViewport(520)
      mockedModel.mockResolvedValue({ provider: 'openai_compatible', model: 'gpt-4o' } as never)
      await withMobileViewport(async () => {
        renderDrawer()
        await open()
        const panel = screen.getByLabelText('跟助手说').closest('[role="dialog"]') as HTMLElement
        expect(panel.style.height).toBe('520px')
      })
    })

    // A desktop drawer has no keyboard to dodge, and pinning it to a measurement
    // it does not need is how the two presentations start disagreeing.
    it('桌面上不动它的高度', async () => {
      installViewport(900)
      mockedModel.mockResolvedValue({ provider: 'openai_compatible', model: 'gpt-4o' } as never)
      renderDrawer()
      await open()
      const panel = screen.getByLabelText('跟助手说').closest('[role="dialog"]') as HTMLElement
      expect(panel.style.height).toBe('')
    })
  })
})
