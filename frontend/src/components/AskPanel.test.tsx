import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { AskPanel } from './AskPanel'
import { askPortfolio } from '@/lib/ask-api'

vi.mock('@/lib/ask-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/ask-api')>('@/lib/ask-api')
  return { ...actual, askPortfolio: vi.fn() }
})

function renderPanel() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <AskPanel portfolioId="p1" />
    </QueryClientProvider>,
  )
}

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('AskPanel', () => {
  /**
   * The answer appears as it is written, not when it is finished.
   *
   * The whole point of the change: an ACP answer takes tens of seconds to minutes,
   * and 「正在思考」 with nothing under it for that long is indistinguishable from a
   * hang. The mock calls onDelta before it resolves, which is exactly the shape the
   * real streaming client has.
   */
  it('渲染流式到达的答案，完成后落成一条正式问答', async () => {
    let emit: ((text: string) => void) | undefined
    let finish: ((result: { answer: string; context_notes: string[] }) => void) | undefined
    vi.mocked(askPortfolio).mockImplementation((_id, _q, _h, _signal, onDelta) => {
      emit = onDelta
      return new Promise((resolve) => {
        finish = resolve
      })
    })
    renderPanel()

    fireEvent.change(screen.getByLabelText('向组合助理提问'), { target: { value: '哪个最危险？' } })
    fireEvent.submit(screen.getByRole('button', { name: '提问' }).closest('form')!)

    await waitFor(() => expect(emit).toBeDefined())
    emit!('最危险的是')
    expect(await screen.findByText('最危险的是')).toBeInTheDocument()
    emit!('白酒指数。')
    expect(await screen.findByText('最危险的是白酒指数。')).toBeInTheDocument()

    finish!({ answer: '最危险的是白酒指数。', context_notes: [] })

    // Exactly once on screen afterwards: the streaming buffer is cleared and the
    // finished turn takes over. Two copies would mean the buffer outlived the turn.
    await waitFor(() => expect(screen.getAllByText('最危险的是白酒指数。')).toHaveLength(1))
  })

  it('提问后渲染问答对', async () => {
    vi.mocked(askPortfolio).mockResolvedValue({ answer: '110022 占 60%，是最大的一笔。', context_notes: [] })
    renderPanel()

    fireEvent.change(screen.getByLabelText('向组合助理提问'), { target: { value: '哪个占比最大？' } })
    fireEvent.click(screen.getByRole('button', { name: '提问' }))

    expect(await screen.findByText('哪个占比最大？')).toBeInTheDocument()
    expect(await screen.findByText(/110022 占 60%/)).toBeInTheDocument()
  })

  // What the answer could not draw on is part of the answer: without it,
  // "没有相关资讯" and "资讯源这次没抓到" read identically.
  it('把「这次能用到哪些数据」跟着答案一起显示', async () => {
    vi.mocked(askPortfolio).mockResolvedValue({
      answer: '这个我没有数据。',
      context_notes: ['以下持仓这次取不到行情，相关问题无法回答：005827'],
    })
    renderPanel()

    fireEvent.change(screen.getByLabelText('向组合助理提问'), { target: { value: '005827 怎么样' } })
    fireEvent.click(screen.getByRole('button', { name: '提问' }))

    expect(await screen.findByText('本次回答可用的数据范围')).toBeInTheDocument()
    expect(screen.getByText(/取不到行情.*005827/)).toBeInTheDocument()
  })

  it('多轮追问时把此前的对话一起送上去', async () => {
    vi.mocked(askPortfolio)
      .mockResolvedValueOnce({ answer: '110022 最大。', context_notes: [] })
      .mockResolvedValueOnce({ answer: '005827 第二。', context_notes: [] })
    renderPanel()

    const input = screen.getByLabelText('向组合助理提问')
    fireEvent.change(input, { target: { value: '哪个最大' } })
    fireEvent.click(screen.getByRole('button', { name: '提问' }))
    await screen.findByText('110022 最大。')

    fireEvent.change(input, { target: { value: '那第二个呢' } })
    fireEvent.click(screen.getByRole('button', { name: '提问' }))

    await waitFor(() =>
      expect(vi.mocked(askPortfolio).mock.calls[1]).toEqual([
        'p1',
        '那第二个呢',
        [{ question: '哪个最大', answer: '110022 最大。' }],
        // The abort signal that makes 停止 reach the server.
        expect.any(AbortSignal),
        // The delta callback. Passing it is what switches the request to the
        // streaming transport, so its presence is part of the contract.
        expect.any(Function),
        // The thought callback, alongside it.
        expect.any(Function),
      ]),
    )
  })

  it('说明回答的数据边界与对话不保存', () => {
    renderPanel()

    expect(screen.getByText(/助理会直接说没有，不会替你猜/)).toBeInTheDocument()
    expect(screen.getByText(/对话不会保存/)).toBeInTheDocument()
  })

  it('还没问过时给可点的示例问题', async () => {
    vi.mocked(askPortfolio).mockResolvedValue({ answer: '答', context_notes: [] })
    renderPanel()

    const suggestion = screen.getByRole('button', { name: '我这个组合里哪个持仓风险最大？' })
    fireEvent.click(suggestion)

    await waitFor(() =>
      expect(askPortfolio).toHaveBeenCalledWith(
        'p1', '我这个组合里哪个持仓风险最大？', [], expect.any(AbortSignal), expect.any(Function), expect.any(Function),
      ),
    )
  })

  it('出错时就地报错，已有的问答不受影响', async () => {
    vi.mocked(askPortfolio)
      .mockResolvedValueOnce({ answer: '第一个答案', context_notes: [] })
      .mockRejectedValueOnce(new Error('boom'))
    renderPanel()

    const input = screen.getByLabelText('向组合助理提问')
    fireEvent.change(input, { target: { value: '第一问' } })
    fireEvent.click(screen.getByRole('button', { name: '提问' }))
    await screen.findByText('第一个答案')

    fireEvent.change(input, { target: { value: '第二问' } })
    fireEvent.click(screen.getByRole('button', { name: '提问' }))

    await waitFor(() => expect(screen.getByText(/boom|失败|错误/)).toBeInTheDocument())
    expect(screen.getByText('第一个答案')).toBeInTheDocument()
  })

  /**
   * A question in flight can be called off, and calling it off actually reaches
   * the server.
   *
   * On ACP one answer starts at forty seconds and routinely passes a minute, and
   * until now the only way out was to watch it finish. The signal is what makes
   * the stop real rather than cosmetic: dropping the connection cancels the
   * request context on the server, which unwinds the model call and kills the
   * agent subprocess with it. A button that merely hid the answer would leave it
   * running and billing.
   */
  it('提问中可以停止，并且真的中止了请求', async () => {
    let sent: AbortSignal | undefined
    vi.mocked(askPortfolio).mockImplementation((_id, _q, _h, signal) => {
      sent = signal
      return new Promise(() => {})
    })
    renderPanel()

    fireEvent.change(screen.getByLabelText('向组合助理提问'), { target: { value: '哪个最危险？' } })
    fireEvent.click(screen.getByRole('button', { name: '提问' }))

    const stop = await screen.findByRole('button', { name: '停止' })
    expect(sent?.aborted).toBe(false)
    fireEvent.click(stop)
    expect(sent?.aborted).toBe(true)
  })

  // Stopping is not losing what you typed: the question stays in the box, so
  // trying again is one press rather than typing it out a second time.
  it('停止之后问题还在输入框里', async () => {
    vi.mocked(askPortfolio).mockImplementation(() => new Promise(() => {}))
    renderPanel()

    fireEvent.change(screen.getByLabelText('向组合助理提问'), { target: { value: '哪个最危险？' } })
    fireEvent.click(screen.getByRole('button', { name: '提问' }))
    fireEvent.click(await screen.findByRole('button', { name: '停止' }))

    await waitFor(() =>
      expect(screen.getByLabelText('向组合助理提问')).toHaveValue('哪个最危险？'),
    )
    // And it does not read as a fault: nothing broke, the reader decided.
    expect(screen.queryByText(/无法连接到服务器/)).toBeNull()
    expect(screen.queryByText(/请求已停止/)).toBeNull()
  })

  it('空问题不发请求', () => {
    renderPanel()
    expect(screen.getByRole('button', { name: '提问' })).toBeDisabled()
    expect(askPortfolio).not.toHaveBeenCalled()
  })
})
