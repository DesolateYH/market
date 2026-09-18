import { afterEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'

vi.mock('@/lib/assistant-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/assistant-api')>('@/lib/assistant-api')
  return { ...actual, assistantTurn: vi.fn(), assistantApply: vi.fn(), assistantTurnWithImage: vi.fn() }
})
// 真的那个要 canvas 和 Image，jsdom 两样都没有。
vi.mock('@/lib/compress-screenshot', () => ({ compressScreenshot: vi.fn(async (file: File) => file) }))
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
import { assistantTurn, assistantTurnWithImage } from '@/lib/assistant-api'
import { getMyAIModel } from '@/lib/me-api'
import { withMobileViewport } from '@/test/viewport'

const mockedTurn = vi.mocked(assistantTurn)
const mockedUpload = vi.mocked(assistantTurnWithImage)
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

/**
 * The eleven controls this FILE renders are 44px on a phone. All of them are
 * reachable there: `AppLayout` mounts the drawer unconditionally, and the bottom
 * bar's raised middle button is what opens it.
 *
 * Not the whole drawer. A reply carrying a proposal renders `ProposalCard` and
 * its field components, and five controls in those are still short — 确认 and
 * the two `size="sm"` selects at 40px, 不改这行 at 40px, and 去掉 <code>, which
 * is a bare underlined `<button>` with no padding at all, about 16px. So the way
 * into a proposal is 44px and the way through it is not; those files are not
 * this one and are left for their own change.
 *
 * The eleven here, and why each was short:
 *
 *   - the screenshot label, 34×36 — `h-9` and a width nobody wrote;
 *   - 发送 / 停止 / 清空对话 / 这是交易记录 / 重新发送 / 重试, 40px — the `sm`
 *     variant's `max-md:h-10`;
 *   - the four SUGGESTIONS buttons, 38px — `p-2` around a 20px line.
 *
 * The Input beside them is `h-10 max-md:h-11`, so the composer row is 44px and
 * `items-end` puts every shortfall at the top edge: a press aimed at the top of
 * the label or of 发送 lands in the gap above it and does nothing. On the label
 * the short axis is also horizontal, which is the worse one — 34px of box, an
 * 8px `gap-2`, then the text field. A press ~12px right of the icon clears both
 * and opens the keyboard instead of the picker.
 *
 * Which is why the label is asserted on BOTH axes, with the same two patterns
 * `mobile-touch-target.test.ts` judges shared components by. `max-md:h-11` is a
 * 34×44 box; that rule's docstring says a height grow alone 「is not an answer」,
 * and the first version of this change shipped exactly that. The rule itself
 * still cannot see this label — its `is36` needs both axes written down, and the
 * label had no width token at all — so the box is now spelled `size-9`, which
 * puts it under that scan for the first time, and this pair of assertions is the
 * belt to its braces.
 *
 * `max-md:` and not a bare `size-11`: this drawer is the desktop's drawer too,
 * and the phone-only spelling is only for `src/mobile/`. `min-h` for the
 * suggestions and `h` for the buttons: only the suggestions wrap.
 *
 * The 40px cases are asserted twice — the grow token present and the `sm`
 * variant's `max-md:h-10` gone. `cn` is `twMerge`, so a correct override drops
 * the smaller token; two phone heights left in one class list would mean the
 * merge did not happen and the winner is whichever Tailwind emitted last.
 */
describe('AssistantDrawer 在手机上的触控尺寸', () => {
  afterEach(() => {
    cleanup()
    localStorage.clear()
    mockedTurn.mockReset()
    mockedUpload.mockReset()
    mockedModel.mockReset()
  })

  const tokens = (element: Element) => element.className.split(/\s+/)

  /** The two patterns `lib/mobile-touch-target.test.ts` accepts as a 44px grow. */
  const GROWS_TALL = /^max-md:(?:size|min-h|h)-11$/
  const GROWS_WIDE = /^max-md:(?:size|min-w|w)-11$/
  const grows = (element: Element, axis: RegExp) => tokens(element).some((token) => axis.test(token))

  const ready = () =>
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })

  // 文件输入是 sr-only，能按的那个框是包着它的 label。
  const uploadLabel = async () =>
    (await screen.findByLabelText('上传截图')).closest('label') as HTMLElement

  it('把上传截图、输入框、发送按钮排成同一行 44px', async () => {
    ready()
    renderDrawer()
    await open()

    expect(grows(await uploadLabel(), GROWS_TALL)).toBe(true)
    // 输入框本来就是 44px，是这一行的参照，不是被改的对象。
    expect(tokens(screen.getByLabelText('跟助手说'))).toContain('max-md:h-11')

    const send = screen.getByRole('button', { name: '发送' })
    expect(tokens(send)).toContain('max-md:h-11')
    expect(tokens(send)).not.toContain('max-md:h-10')
  })

  /**
   * 上传截图那个框两个方向都得长。
   *
   * 它在流里只有一个 16px 的图标（file input 是 sr-only，绝对定位，`gap-1` 因此
   * 一点宽度都不贡献），所以宽是 1+8+16+8+1=34px，写死高度只会得到 34×44 —— 第一版
   * 交的就是这个。
   */
  it('两个方向都长到 44px，只长高不算', async () => {
    ready()
    renderDrawer()
    await open()

    const label = await uploadLabel()
    expect(grows(label, GROWS_TALL)).toBe(true)
    expect(grows(label, GROWS_WIDE)).toBe(true)

    // 规则本身得能否掉只长高的写法，否则它什么都没测。
    const heightOnly = { className: 'inline-flex h-9 max-md:h-11 shrink-0' } as Element
    expect(grows(heightOnly, GROWS_TALL)).toBe(true)
    expect(grows(heightOnly, GROWS_WIDE)).toBe(false)
  })

  // 发送按钮变成停止按钮，不是旁边多一个，所以这一格的尺寸必须跟着走。
  it('停止按钮占的是发送按钮那一格，高度一样', async () => {
    ready()
    mockedTurn.mockImplementation(() => new Promise(() => {}))
    renderDrawer()
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '记一笔')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))

    const stop = await screen.findByRole('button', { name: '停止' })
    expect(tokens(stop)).toContain('max-md:h-11')
    expect(tokens(stop)).not.toContain('max-md:h-10')
  })

  // 清空对话是抽屉标题栏里唯一能按的东西，也是整段对话唯一的出口。
  it('标题栏的清空对话也是 44px', async () => {
    ready()
    renderDrawer()
    await open()

    const forget = await screen.findByRole('button', { name: '清空对话' })
    expect(tokens(forget)).toContain('max-md:h-11')
    expect(tokens(forget)).not.toContain('max-md:h-10')
  })

  /**
   * 空状态的四个建议是新用户在手机上按的第一个东西，四个连着排、只隔 8px。
   * 按偏了不是没反应，是发出另一个问题。它们共用一条 className，所以验一个就够。
   * 用 min-h：窄屏上这几句会折行，写死高度会把第二行压出去。
   */
  it('空状态的建议按钮是 44px，且会折行', async () => {
    ready()
    renderDrawer()
    await open()

    const suggestion = await screen.findByRole('button', { name: '昨天买了 1000 块 110022' })
    expect(tokens(suggestion)).toContain('max-md:min-h-11')
  })

  // 出错和停止之后，这两个按钮是唯一的出路，按不中就只能重打一遍问题。
  it('重试和重新发送也是 44px', async () => {
    ready()
    mockedTurn.mockRejectedValueOnce(new Error('upstream down'))
    renderDrawer()
    await open()

    await userEvent.type(await screen.findByLabelText('跟助手说'), '记一笔')
    await userEvent.click(screen.getByRole('button', { name: '发送' }))

    const retry = await screen.findByRole('button', { name: '重试' })
    expect(tokens(retry)).toContain('max-md:h-11')
    expect(tokens(retry)).not.toContain('max-md:h-10')

    mockedTurn.mockImplementationOnce(() => new Promise(() => {}))
    await userEvent.click(retry)
    await userEvent.click(await screen.findByRole('button', { name: '停止' }))

    const again = await screen.findByRole('button', { name: '重新发送' })
    expect(tokens(again)).toContain('max-md:h-11')
    expect(tokens(again)).not.toContain('max-md:h-10')
  })

  // 带图而文字沉默时这是另一种读法，按不中就只能重传一次截图。
  it('识别状态里的「这是交易记录」也是 44px', async () => {
    ready()
    mockedUpload.mockResolvedValue({
      reply: '在识别了',
      proposals: [],
      task_id: 't1',
      import_id: 'i1',
    } as never)
    renderDrawer('/portfolios/p1')
    await open()

    await userEvent.upload(
      await screen.findByLabelText('上传截图'),
      new File(['x'], 'holdings.png', { type: 'image/png' }),
    )

    const asTrades = await screen.findByRole('button', { name: '这是交易记录' })
    expect(tokens(asTrades)).toContain('max-md:h-11')
    expect(tokens(asTrades)).not.toContain('max-md:h-10')
  })
})
