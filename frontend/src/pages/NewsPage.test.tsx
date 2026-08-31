import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, cleanup, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { NewsPage } from './NewsPage'
import { withMobileViewport } from '@/test/viewport'

vi.mock('@/lib/news-api', async (importOriginal) => ({
  ...(await importOriginal() as object),
  listNews: vi.fn(),
  listNewsFilters: vi.fn(),
  refreshNews: vi.fn(),
  getNewsDigest: vi.fn(),
  listNewsDigests: vi.fn(),
  refreshNewsDigest: vi.fn(),
  listRelevantNews: vi.fn().mockResolvedValue([]),
}))
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() } }))
const mockUseAuth = vi.fn()
vi.mock('@/components/auth-context', () => ({ useAuth: () => mockUseAuth() }))

import { listNews, listNewsFilters, refreshNews, getNewsDigest, listNewsDigests, refreshNewsDigest, listRelevantNews } from '@/lib/news-api'
import { toast } from 'sonner'

const sampleDigest = {
  id: 'd1',
  summary: '## 今日主线\n市场回暖。',
  article_count: 5,
  status: 'completed' as const,
  industries: [
    { industry: '半导体', sentiment: 'positive' as const, impact: '国产替代加速', articles: ['芯片大涨'] },
    { industry: '房地产', sentiment: 'negative' as const, impact: '销售下滑', articles: [] },
  ],
  warnings: [],
  model: 'gpt-4o-mini',
  window_from: 0,
  window_to: 0,
  created_at: '2026-06-29T00:00:00Z',
}

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <NewsPage />
    </QueryClientProvider>,
  )
}

describe('NewsPage', () => {
  beforeEach(() => {
    mockUseAuth.mockReturnValue({ user: { id: 'u1', username: 'admin', role: 'admin' }, status: 'authenticated' })
    vi.mocked(listNewsFilters).mockResolvedValue({ sources: [{ key: 'sina', label: '新浪财经' }], categories: ['宏观'] })
    vi.mocked(listNews).mockResolvedValue([
      { id: 'n1', title: '央行宣布降准', url: 'https://x/1', source_key: 'sina', source_label: '新浪财经', category: '宏观', published_at: 0, fetched_at: 0 },
    ])
    vi.mocked(refreshNews).mockResolvedValue({ fetched: 3, warnings: [] })
    vi.mocked(getNewsDigest).mockResolvedValue(sampleDigest)
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('renders news items', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('央行宣布降准')).toBeInTheDocument())
  })

  it('lets an admin trigger a manual refresh', async () => {
    renderPage()
    await waitFor(() => screen.getByText('央行宣布降准'))
    fireEvent.click(screen.getByRole('button', { name: /刷新/ }))
    await waitFor(() => expect(refreshNews).toHaveBeenCalled())
  })

  it('hides the refresh button for non-admin users', async () => {
    mockUseAuth.mockReturnValue({ user: { id: 'u2', username: 'user', role: 'member' }, status: 'authenticated' })
    renderPage()
    await waitFor(() => screen.getByText('央行宣布降准'))
    expect(screen.queryByRole('button', { name: /刷新/ })).not.toBeInTheDocument()
  })

  it('tailors the empty state when a filter is active', async () => {
    vi.mocked(listNews).mockResolvedValue([])
    renderPage()
    await waitFor(() => expect(screen.getByRole('button', { name: '新浪财经' })).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '新浪财经' }))
    expect(await screen.findByText('没有匹配的资讯')).toBeInTheDocument()
  })

  it('switches to holdings-related news and back', async () => {
    vi.mocked(listRelevantNews).mockResolvedValue([
      { id: 'n9', title: '贵州茅台三季报', url: 'https://x/9', source_key: 'sina', source_label: '新浪财经', category: '公司', published_at: 0, fetched_at: 0 },
    ])
    renderPage()
    await waitFor(() => expect(screen.getByText('央行宣布降准')).toBeInTheDocument())

    fireEvent.click(screen.getByRole('button', { name: '与我持仓相关' }))
    expect(await screen.findByText('贵州茅台三季报')).toBeInTheDocument()
    expect(screen.queryByText('央行宣布降准')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: '全部资讯' }))
    expect(await screen.findByText('央行宣布降准')).toBeInTheDocument()
  })

  it('explains an empty holdings-related list', async () => {
    vi.mocked(listRelevantNews).mockResolvedValue([])
    renderPage()
    await waitFor(() => expect(screen.getByText('央行宣布降准')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '与我持仓相关' }))
    expect(await screen.findByText('暂无与持仓相关的资讯')).toBeInTheDocument()
  })

  it('notes when the filter options fail to load', async () => {
    vi.mocked(listNewsFilters).mockRejectedValue(new Error('boom'))
    renderPage()
    expect(await screen.findByText(/筛选选项加载失败/)).toBeInTheDocument()
  })

  it('searches the whole feed server-side with a debounced keyword', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('央行宣布降准')).toBeInTheDocument())
    vi.mocked(listNews).mockResolvedValue([
      { id: 'n2', title: '某科技公司发布财报', summary: '营收增长', url: 'https://x/2', source_key: 'sina', source_label: '新浪财经', category: '公司', published_at: 0, fetched_at: 0 },
    ])
    fireEvent.change(screen.getByLabelText('搜索资讯'), { target: { value: ' 财报 ' } })
    await waitFor(
      () => expect(listNews).toHaveBeenCalledWith(expect.objectContaining({ q: '财报' })),
      { timeout: 2000 },
    )
    expect(await screen.findByText('某科技公司发布财报')).toBeInTheDocument()
  })

  it('tailors the empty state to the searched keyword', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('央行宣布降准')).toBeInTheDocument())
    vi.mocked(listNews).mockResolvedValue([])
    fireEvent.change(screen.getByLabelText('搜索资讯'), { target: { value: '不存在的词' } })
    expect(await screen.findByText('换个关键词试试', undefined, { timeout: 2000 })).toBeInTheDocument()
  })
})

describe('NewsPage digest panel', () => {
  beforeEach(() => {
    mockUseAuth.mockReturnValue({ user: { id: 'u1', username: 'admin', role: 'admin' }, status: 'authenticated' })
    vi.mocked(listNewsFilters).mockResolvedValue({ sources: [], categories: [] })
    vi.mocked(listNews).mockResolvedValue([])
    vi.mocked(refreshNews).mockResolvedValue({ fetched: 0, warnings: [] })
    vi.mocked(getNewsDigest).mockResolvedValue(sampleDigest)
    vi.mocked(listNewsDigests).mockResolvedValue([sampleDigest])
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('lets an admin generate a digest on demand', async () => {
    vi.mocked(refreshNewsDigest).mockResolvedValue({ id: 'd2', skipped: false })
    renderPage()
    await waitFor(() => expect(screen.getByText('半导体')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '生成解读' }))
    await waitFor(() => expect(refreshNewsDigest).toHaveBeenCalled())
    await waitFor(() => expect(vi.mocked(toast.success)).toHaveBeenCalled())
  })

  it('explains a skipped generation instead of claiming success', async () => {
    vi.mocked(refreshNewsDigest).mockResolvedValue({ id: '', skipped: true })
    renderPage()
    await waitFor(() => expect(screen.getByText('半导体')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: '生成解读' }))
    await waitFor(() => expect(vi.mocked(toast.info)).toHaveBeenCalled())
    expect(vi.mocked(toast.success)).not.toHaveBeenCalled()
  })

  it('offers generation from the empty digest card too', async () => {
    vi.mocked(getNewsDigest).mockResolvedValue(null)
    renderPage()
    await waitFor(() => expect(screen.getByText(/暂无资讯解读/)).toBeInTheDocument())
    expect(screen.getByRole('button', { name: '生成解读' })).toBeInTheDocument()
  })

  it('hides the generate button from non-admins', async () => {
    mockUseAuth.mockReturnValue({ user: { id: 'u2', username: 'user', role: 'member' }, status: 'authenticated' })
    renderPage()
    await waitFor(() => expect(screen.getByText('半导体')).toBeInTheDocument())
    expect(screen.queryByRole('button', { name: '生成解读' })).not.toBeInTheDocument()
  })

  it('renders digest summary and industry impacts', async () => {
    renderPage()
    expect(await screen.findByText('半导体')).toBeInTheDocument()
    expect(screen.getByText('房地产')).toBeInTheDocument()
    expect(screen.getByText(/国产替代加速/)).toBeInTheDocument()
    // example article headline behind the industry impact
    expect(screen.getByText(/芯片大涨/)).toBeInTheDocument()
  })

  it('renders nothing while the digest is loading', () => {
    vi.mocked(getNewsDigest).mockReturnValue(new Promise(() => {}))
    renderPage()
    expect(screen.queryByText('资讯解读')).not.toBeInTheDocument()
    expect(screen.queryByText(/暂无资讯解读/)).not.toBeInTheDocument()
  })

  it('shows why the last generation failed', async () => {
    // /news/digest only returns completed digests, so a failed nightly run is
    // only visible through the history list.
    vi.mocked(getNewsDigest).mockResolvedValue(null)
    vi.mocked(listNewsDigests).mockResolvedValue([
      { ...sampleDigest, id: 'dfail', status: 'failed', error_message: 'AI 返回超时', created_at: '2026-06-29T09:00:00Z' },
    ])
    renderPage()
    expect(await screen.findByText(/上次生成失败/)).toBeInTheDocument()
    expect(screen.getByText(/AI 返回超时/)).toBeInTheDocument()
  })

  it('keeps the plain empty state when nothing was ever generated', async () => {
    vi.mocked(getNewsDigest).mockResolvedValue(null)
    vi.mocked(listNewsDigests).mockResolvedValue([])
    renderPage()
    expect(await screen.findByText(/暂无资讯解读/)).toBeInTheDocument()
    expect(screen.queryByText(/上次生成失败/)).not.toBeInTheDocument()
  })

  it('shows the empty state when the latest digest failed', async () => {
    vi.mocked(getNewsDigest).mockResolvedValue({ ...sampleDigest, status: 'failed' })
    renderPage()
    expect(await screen.findByText(/暂无资讯解读/)).toBeInTheDocument()
  })

  it('switches to a historical digest via the 往期解读 select', async () => {
    const older = {
      ...sampleDigest,
      id: 'd0',
      summary: '## 昨日主线\n市场回调。',
      industries: [{ industry: '券商', sentiment: 'neutral' as const, impact: '成交量萎缩', articles: [] }],
      created_at: '2026-06-28T00:00:00Z',
    }
    vi.mocked(listNewsDigests).mockResolvedValue([sampleDigest, older])
    renderPage()
    await waitFor(() => expect(screen.getByText('半导体')).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('往期解读'), { target: { value: 'd0' } })
    await waitFor(() => expect(screen.getByText('券商')).toBeInTheDocument())
    expect(screen.queryByText('半导体')).not.toBeInTheDocument()
  })

  it('hides the history select when there is only one digest', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('半导体')).toBeInTheDocument())
    expect(screen.queryByLabelText('往期解读')).not.toBeInTheDocument()
  })

  it('shows an error hint with retry when the digest fails to load', async () => {
    vi.mocked(getNewsDigest).mockRejectedValue(new Error('boom'))
    renderPage()
    expect(await screen.findByText(/解读加载失败/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '重试' })).toBeInTheDocument()
  })

  it('styles the summary with the in-repo .markdown rules, not the absent typography plugin', async () => {
    renderPage()
    const heading = await screen.findByText('今日主线')
    const container = heading.parentElement!
    expect(container.className).toMatch(/\bmarkdown\b/)
    expect(container.className).not.toMatch(/prose/)
  })

  it('paints 利好 red and 利空 green, like every other number in the app', async () => {
    renderPage()
    // The whole impact card is tinted; the label just inherits it.
    const positive = (await screen.findByText('利好')).closest('div.rounded-lg')!
    expect(positive.className).toMatch(/text-up/)
    expect(positive.className).not.toMatch(/emerald|green/)
    const negative = (await screen.findByText('利空')).closest('div.rounded-lg')!
    expect(negative.className).toMatch(/text-down/)
    expect(negative.className).not.toMatch(/\bred-/)
  })
})

describe('NewsPage 手机端', () => {
  beforeEach(() => {
    mockUseAuth.mockReturnValue({ user: { id: 'u1', username: 'admin', role: 'admin' }, status: 'authenticated' })
    vi.mocked(listNewsFilters).mockResolvedValue({
      sources: [{ key: 'sina', label: '新浪财经' }, { key: 'wallstreet', label: '华尔街见闻' }],
      categories: ['宏观', '公司', '基金'],
    })
    vi.mocked(listNews).mockResolvedValue([
      { id: 'n1', title: '央行宣布降准', url: 'https://x/1', source_key: 'sina', source_label: '新浪财经', category: '宏观', published_at: 0, fetched_at: 0 },
    ] as never)
    vi.mocked(getNewsDigest).mockResolvedValue({ status: 'pending' } as never)
    vi.mocked(listNewsDigests).mockResolvedValue([])
  })
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  // Three stacked filter rows, each wrapping to two or three lines of 44px
  // pills, put 300px of controls above the first article on a 390px screen.
  it('三排筛选各自横向滚动，不再换行堆高', async () => {
    await withMobileViewport(async () => {
      renderPage()
      const scope = (await screen.findByText('范围')).parentElement!
      expect(scope.className).toContain('max-md:overflow-x-auto')
      for (const label of ['来源', '分类']) {
        expect(screen.getByText(label).parentElement!.className).toContain('max-md:overflow-x-auto')
      }
    })
  })

  it('搜索框在手机上占满整列', async () => {
    await withMobileViewport(async () => {
      renderPage()
      const search = await screen.findByLabelText('搜索资讯')
      expect(search.className).toContain('max-md:max-w-none')
    })
  })
})
