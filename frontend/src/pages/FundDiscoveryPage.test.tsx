import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { FundDiscoveryPage } from './FundDiscoveryPage'
import { TaskCenterContext, type TaskCenterValue } from '@/components/task-center-context'
import { listWatchlists, updateWatchlist } from '@/lib/watchlist-api'
import { withMobileViewport } from '@/test/viewport'

vi.mock('@/lib/industry-api', () => ({
  listIndustries: vi.fn().mockResolvedValue([{ key: 'baijiu', label: '食品饮料/白酒' }]),
  listIndustryRuns: vi.fn().mockResolvedValue([
    { id: 'ir1', industry_key: 'baijiu', industry_label: '食品饮料/白酒', status: 'completed', picks_count: 1, warnings_count: 0, created_at: '2026-06-27T00:00:00Z' },
  ]),
  getIndustryRun: vi.fn().mockResolvedValue({
    id: 'ir1', industry_key: 'baijiu', industry_label: '食品饮料/白酒', status: 'completed',
    report: '# 报告', warnings: [], created_at: '2026-06-27T00:00:00Z',
    picks: [{ code: '161725', name: '招商中证白酒指数C', score: 0.9, reason: '龙头集中度高', risk_note: '单一行业波动', position_note: '距高点回撤 12.5%，未追高', drawdown_from_recent_high_pct: -12.5, position: 0, return_1y: 12.3 }],
  }),
}))

vi.mock('@/lib/watchlist-api', () => ({
  listWatchlists: vi.fn().mockResolvedValue([]),
  updateWatchlist: vi.fn().mockResolvedValue(undefined),
}))

function renderPage(value?: Partial<TaskCenterValue>) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const ctx = {
    tasks: [],
    enqueuePortfolioAnalysis: vi.fn(),
    enqueueRecommendation: vi.fn(),
    enqueueIndustryRecommendation: vi.fn().mockResolvedValue('task-x'),
    enqueueQuickAnalysis: vi.fn(),
    getTask: () => undefined,
    cancel: vi.fn(),
    retry: vi.fn(),
    clear: vi.fn(),
    clearFinished: vi.fn(),
    ...value,
  } as unknown as TaskCenterValue
  return {
    ctx,
    ...render(
      <QueryClientProvider client={qc}>
        <TaskCenterContext.Provider value={ctx}>
          <MemoryRouter><FundDiscoveryPage /></MemoryRouter>
        </TaskCenterContext.Provider>
      </QueryClientProvider>,
    ),
  }
}

describe('FundDiscoveryPage', () => {
  afterEach(() => cleanup())

  it('renders the latest run picks', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('招商中证白酒指数C')).toBeInTheDocument())
    expect(screen.getByText('龙头集中度高')).toBeInTheDocument()
    expect(screen.getByText('距高点回撤 12.5%，未追高')).toBeInTheDocument()
    expect(screen.getByText(/距近期高点 -12\.5%/)).toBeInTheDocument()
  })

  it('explains a failed run instead of showing a bare "failed"', async () => {
    const api = await import('@/lib/industry-api')
    vi.mocked(api.getIndustryRun).mockResolvedValueOnce({
      id: 'ir2', industry_key: 'baijiu', industry_label: '食品饮料/白酒', status: 'failed',
      report: '', warnings: [], picks: [], created_at: '2026-06-27T00:00:00Z',
      error_message: 'upstream 502',
    } as never)
    renderPage()
    await waitFor(() => expect(screen.getByText('生成失败')).toBeInTheDocument())
    expect(screen.getByText(/upstream 502/)).toBeInTheDocument()
    expect(screen.queryByText(/· failed/)).not.toBeInTheDocument()
  })

  it('labels the run status in Chinese', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('招商中证白酒指数C')).toBeInTheDocument())
    expect(screen.getByText(/· 已完成/)).toBeInTheDocument()
  })

  it('links each pick to a quick analysis', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByText('招商中证白酒指数C')).toBeInTheDocument())
    expect(screen.getByRole('link', { name: '快速分析' })).toHaveAttribute('href', '/quick-analyze?code=161725')
  })

  it('enqueues an industry recommendation when an industry is chosen', async () => {
    const user = userEvent.setup()
    const { ctx } = renderPage()
    await waitFor(() => expect(screen.getByRole('button', { name: '食品饮料/白酒' })).toBeInTheDocument())
    await user.click(screen.getByRole('button', { name: '食品饮料/白酒' }))
    await user.click(screen.getByRole('button', { name: '推荐优秀基金' }))
    await waitFor(() => expect(ctx.enqueueIndustryRecommendation).toHaveBeenCalledWith('baijiu'))
  })

  it('copies the run report markdown to the clipboard', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    renderPage()
    await waitFor(() => expect(screen.getByText('整体说明')).toBeInTheDocument())
    fireEvent.click(screen.getByRole('button', { name: /复制/ }))
    // A copied report leaves the app with no AIDisclaimer element under it, so
    // the export carries the sentence itself.
    await waitFor(() => {
      const copied = writeText.mock.calls[0][0] as string
      expect(copied).toContain('# 报告')
      expect(copied).toContain('不构成投资建议')
    })
  })

  it('styles the report with the in-repo .markdown rules, not the absent typography plugin', async () => {
    renderPage()
    const heading = await screen.findByText('报告')
    const container = heading.parentElement!
    expect(container.className).toMatch(/\bmarkdown\b/)
    expect(container.className).not.toMatch(/prose/)
  })

  // The run list decides which run is shown; claiming "还没有推荐" before it
  // lands tells returning users their history is gone.
  it('does not claim there are no recommendations while the history is still loading', async () => {
    const api = await import('@/lib/industry-api')
    vi.mocked(api.listIndustryRuns).mockReturnValueOnce(new Promise(() => {}))
    renderPage()
    expect(screen.queryByText('还没有推荐')).not.toBeInTheDocument()
    expect(screen.getByTestId('runs-loading')).toBeInTheDocument()
  })

  it('adds a pick to the selected watchlist', async () => {
    vi.mocked(listWatchlists).mockResolvedValue([
      { id: 'w1', name: '我的自选', items: [], created_at: '2026-06-27T00:00:00Z', updated_at: '2026-06-27T00:00:00Z' },
    ])
    const user = userEvent.setup()
    renderPage()
    await waitFor(() => expect(screen.getByText('招商中证白酒指数C')).toBeInTheDocument())
    await user.selectOptions(screen.getByLabelText('加入自选目标列表'), 'w1')
    await user.click(screen.getByRole('button', { name: '加入自选' }))
    await waitFor(() =>
      expect(vi.mocked(updateWatchlist)).toHaveBeenCalledWith('w1', {
        name: '我的自选',
        items: [{ code: '161725', note: '招商中证白酒指数C' }],
      }),
    )
  })

  /**
   * The card header put 快速分析 + 加入自选 opposite the fund's name. Those two are
   * 150px of a 390px screen, and the name they squeeze is
   * 「招商中证白酒指数（LOF）A」 — the thing the card exists to show.
   */
  describe('在手机上', () => {
    it('基金卡的两个操作各占半行，名称拿到整行', async () => {
      await withMobileViewport(async () => {
        renderPage()
        const analyze = await screen.findByRole('link', { name: '快速分析' })
        expect(analyze.className).toContain('max-md:flex-1')
        expect(screen.getByRole('button', { name: '加入自选' }).className).toContain('max-md:flex-1')
        // The name and the code both stay readable rather than being wrapped
        // into a column beside the buttons.
        expect(screen.getByText(/招商中证白酒指数C/)).toBeInTheDocument()
        expect(screen.getByText(/161725/)).toBeInTheDocument()
      })
    })

    // A wrapped row of twenty industry pills at 28px: missing one by 8px does not
    // do nothing, it starts a model run on the neighbouring industry.
    it('行业筛选 chip 至少 44px 高', async () => {
      await withMobileViewport(async () => {
        renderPage()
        const chip = await screen.findByRole('button', { name: '食品饮料/白酒' })
        expect(chip.className).toContain('max-md:min-h-11')
      })
    })
  })
})
