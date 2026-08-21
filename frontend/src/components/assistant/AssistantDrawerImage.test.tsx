import { afterEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { Task } from '@/types'

vi.mock('@/lib/assistant-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/assistant-api')>('@/lib/assistant-api')
  return { ...actual, assistantTurn: vi.fn(), assistantTurnWithImage: vi.fn(), assistantApply: vi.fn() }
})
vi.mock('@/lib/me-api', () => ({ getMyAIModel: vi.fn() }))
vi.mock('@/lib/portfolio-api', () => ({ listPortfolios: vi.fn(), getPortfolio: vi.fn() }))
vi.mock('@/lib/portfolio-import-api', () => ({ getPortfolioImportPreview: vi.fn() }))
vi.mock('@/components/auth-context', () => ({ useAuth: () => ({ user: { role: 'admin' }, status: 'authenticated' }) }))

// 识别跑在任务中心：这个 map 就是那台服务器。
const tasks = new Map<string, Task>()
vi.mock('@/components/task-center-context', () => ({
  useTaskCenter: () => ({ getTask: (id?: string | null) => (id ? tasks.get(id) : undefined) }),
}))

import { AssistantDrawer } from './AssistantDrawer'
import { openAssistant } from '@/lib/assistant-open'
import { assistantTurnWithImage } from '@/lib/assistant-api'
import { getMyAIModel } from '@/lib/me-api'
import { getPortfolioImportPreview } from '@/lib/portfolio-import-api'

const mockedUpload = vi.mocked(assistantTurnWithImage)
const mockedModel = vi.mocked(getMyAIModel)
const mockedPreview = vi.mocked(getPortfolioImportPreview)

const recognizing = (id = 'task-1'): Task => ({
  id, type: 'portfolio_import', label: '截图导入（助手）', status: 'running',
  stage: 'recognize', stage_message: '正在识别截图 3/11 段', created_at: 1, can_retry: false,
})
const finished = (id = 'task-1'): Task => ({
  id, type: 'portfolio_import', label: '截图导入（助手）', status: 'succeeded',
  created_at: 1, can_retry: false,
})

// candidates 和 warnings 是必填的：省掉它们 tsc -b 会拦下来。
function previewItem(name: string, amount: number) {
  return { name, amount, candidates: [], warnings: [] }
}

function png() {
  return new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], 'holdings.png', { type: 'image/png' })
}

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

async function openDrawer() {
  await act(async () => {
    openAssistant()
  })
}

describe('AssistantDrawer with a picture', () => {
  afterEach(() => {
    cleanup()
    localStorage.clear()
    tasks.clear()
    mockedUpload.mockReset()
    mockedModel.mockReset()
    mockedPreview.mockReset()
  })

  // 识别还在跑的时候不能已经有卡片：那张卡上的数只有预览里才有。
  it('offers nothing while the recognition is still running', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedUpload.mockResolvedValueOnce({
      reply: '我理解成：持仓截图，正在识别，识别完把结果给你。',
      proposals: [],
      task_id: 'task-1',
      import_id: 'import-1',
    })
    tasks.set('task-1', recognizing())
    renderDrawer()
    await openDrawer()

    await userEvent.upload(await screen.findByLabelText('上传截图'), png())

    await waitFor(() => expect(mockedUpload).toHaveBeenCalledTimes(1))
    // 进度用任务自己那句话，和导入表单里显示的是同一句。
    expect(await screen.findByText(/正在识别截图 3\/11 段/)).toBeTruthy()
    expect(screen.queryByRole('link', { name: '去导入预览确认' })).toBeNull()
    expect(mockedPreview).not.toHaveBeenCalled()
  })

  // 卡片上的数和分段报告都来自预览：后端那一轮答完时识别还没跑。
  it('builds the card from the preview once recognition has finished', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedUpload.mockResolvedValueOnce({
      reply: '我理解成：持仓截图，正在识别，识别完把结果给你。',
      proposals: [],
      task_id: 'task-1',
      import_id: 'import-1',
    })
    mockedPreview.mockResolvedValueOnce({
      id: 'import-1',
      items: [previewItem('易方达消费', 1000), previewItem('鹏华新能源', 2000)],
      warnings: ['第 3 段没认出来'],
      engine: 'vision',
      ocr_provider: '',
    })
    tasks.set('task-1', finished())
    renderDrawer()
    await openDrawer()

    await userEvent.upload(await screen.findByLabelText('上传截图'), png())

    expect(await screen.findByText('认出 2 个持仓')).toBeTruthy()
    expect(screen.getByText('第 3 段没认出来')).toBeTruthy()
    expect(screen.getByRole('link', { name: '去导入预览确认' })).toHaveAttribute(
      'href',
      '/portfolios/new?import=import-1',
    )
    // 只捞一次预览：重捞会把用户在预览页填过的东西盖掉。
    expect(mockedPreview).toHaveBeenCalledTimes(1)
  })

  // 在某本账上传，深链就落到那本账的编辑页。
  it('lands the deep link on the book the user was looking at', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedUpload.mockResolvedValueOnce({ reply: '正在识别', proposals: [], task_id: 'task-1', import_id: 'import-1' })
    mockedPreview.mockResolvedValueOnce({
      id: 'import-1', items: [previewItem('易方达消费', 1000)], warnings: [], engine: 'vision', ocr_provider: '',
    })
    tasks.set('task-1', finished())
    renderDrawer('/portfolios/p1')
    await openDrawer()

    await userEvent.upload(await screen.findByLabelText('上传截图'), png())

    expect(await screen.findByRole('link', { name: '去导入预览确认' })).toHaveAttribute(
      'href',
      '/portfolios/p1/edit?import=import-1',
    )
  })

  // 那个切换：同一张图按成交记录再读一次。
  it('can re-read the same picture as a trade record', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedUpload.mockResolvedValueOnce({ reply: '正在识别', proposals: [], task_id: 'task-1', import_id: 'import-1' })
    tasks.set('task-1', recognizing())
    renderDrawer('/portfolios/p1')
    await openDrawer()

    await userEvent.upload(await screen.findByLabelText('上传截图'), png())
    await waitFor(() => expect(mockedUpload).toHaveBeenCalledTimes(1))
    expect(mockedUpload.mock.calls[0][0].intent).toBeUndefined()

    mockedUpload.mockResolvedValueOnce({
      reply: '从这张图上读到 1 笔，逐笔确认一下。',
      proposals: [{
        kind: 'add_trade', summary: '我理解成：记一笔流水', portfolio_id: 'p1',
        trade: { code: '110022', side: 'buy', trade_date: '2026-08-20', amount: 1000 },
      }],
    })
    await userEvent.click(await screen.findByRole('button', { name: '这是交易记录' }))

    await waitFor(() => expect(mockedUpload).toHaveBeenCalledTimes(2))
    expect(mockedUpload.mock.calls[1][0].intent).toBe('add_trade')
    expect(await screen.findByText('我理解成：记一笔流水')).toBeTruthy()
    // 换了读法，原来那个识别就不等了。
    expect(screen.queryByText(/正在识别截图/)).toBeNull()
  })

  // 识别失败要说识别失败，不能停在「正在识别」上。
  it('says the recognition failed instead of waiting forever', async () => {
    mockedModel.mockResolvedValue({ provider: 'openai', model_label: 'gpt', ready: true })
    mockedUpload.mockResolvedValueOnce({ reply: '正在识别', proposals: [], task_id: 'task-1', import_id: 'import-1' })
    tasks.set('task-1', {
      id: 'task-1', type: 'portfolio_import', label: '截图导入（助手）', status: 'failed',
      error: '视觉识别失败，OCR 回退也失败', created_at: 1, can_retry: true,
    })
    renderDrawer()
    await openDrawer()

    await userEvent.upload(await screen.findByLabelText('上传截图'), png())

    expect(await screen.findByText(/视觉识别失败，OCR 回退也失败/)).toBeTruthy()
    expect(mockedPreview).not.toHaveBeenCalled()
  })
})
