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
})
