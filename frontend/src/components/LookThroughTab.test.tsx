import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { LookThroughTab } from './LookThroughTab'
import { withMobileViewport } from '@/test/viewport'
import { fetchLookThrough, type LookThroughResult } from '@/lib/look-through-api'

vi.mock('@/lib/look-through-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/look-through-api')>('@/lib/look-through-api')
  // The industry card the tab now renders fetches on its own; left real it would
  // make a request from jsdom and turn this file's results into network luck.
  return { ...actual, fetchLookThrough: vi.fn(), fetchIndustryMix: vi.fn() }
})

const resolved: LookThroughResult = {
  total_amount: 100000,
  covered_amount: 50000,
  weighted_coverage_pct: 56.15,
  oldest_report_date: '2026-06-30',
  stocks: [
    { stock_code: '600519', stock_name: '贵州茅台', amount: 2931, weight_pct: 2.93, via_funds: ['110022'] },
    { stock_code: '000333', stock_name: '美的集团', amount: 2793, weight_pct: 2.79, via_funds: ['110022'] },
  ],
  overlaps: [
    { fund_a: '110022', fund_b: '519068', shared_stocks: ['600519'], overlap_pct: 24.5 },
  ],
  uncovered_funds: [
    { code: '000961', name: '沪深300ETF联接', amount: 50000, reason: '十大重仓仅占该基金净值的 0.53%（低于 10%），可能是联接基金或以债券为主，穿透结果不可用' },
  ],
  findings: [
    { rule: 'fund_overlap', severity: 'warning', title: '110022 与 519068 重仓重叠 24.5%', detail: '两只基金各自净值的 24.5% 押在同一批 1 只股票上。' },
  ],
}

function renderTab() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <LookThroughTab portfolioId="p1" />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('LookThroughTab', () => {
  // The coverage figure qualifies every number on the page. Without it a "2.93%
  // in 贵州茅台" reads as the whole truth when it is 2.93% of the part that can
  // be seen.
  it('绝不脱离覆盖率单独给出穿透数字', async () => {
    vi.mocked(fetchLookThrough).mockResolvedValue(resolved)
    renderTab()

    expect(await screen.findByText('56.1%')).toBeInTheDocument()
    expect(screen.getByText(/最早报告期 2026-06-30/)).toBeInTheDocument()
    expect(screen.getByText(/基金按季度披露/)).toBeInTheDocument()
  })

  it('列出未能穿透的持仓及其原因，并说明它们没进任何计算', async () => {
    vi.mocked(fetchLookThrough).mockResolvedValue(resolved)
    renderTab()

    expect(await screen.findByText('000961')).toBeInTheDocument()
    expect(screen.getByText(/可能是联接基金/)).toBeInTheDocument()
    expect(screen.getByText(/不是「没有风险」，只是看不到/)).toBeInTheDocument()
  })

  it('渲染体检结论与基金重叠', async () => {
    vi.mocked(fetchLookThrough).mockResolvedValue(resolved)
    renderTab()

    expect(await screen.findByText('110022 与 519068 重仓重叠 24.5%')).toBeInTheDocument()
    expect(screen.getByText('24.5%')).toBeInTheDocument()
    expect(screen.getByText(/较小的那个/)).toBeInTheDocument()
  })

  // Nothing resolved is a real answer with a real explanation, not an error and
  // not a blank panel — and the reasons are the whole point of showing it.
  it('一只都没穿透到时说明原因，而不是报错或留白', async () => {
    vi.mocked(fetchLookThrough).mockResolvedValue({
      ...resolved,
      covered_amount: 0,
      weighted_coverage_pct: 0,
      stocks: [],
      overlaps: [],
      findings: [],
    })
    renderTab()

    expect(await screen.findByText('本次没有可用的穿透数据')).toBeInTheDocument()
    expect(screen.getByText(/可能是联接基金/)).toBeInTheDocument()
  })

  it('没有触发任何规则时说清「空的是什么」', async () => {
    vi.mocked(fetchLookThrough).mockResolvedValue({ ...resolved, findings: [] })
    renderTab()

    expect(await screen.findByText(/没有触发任何体检规则/)).toBeInTheDocument()
  })

  it('取数失败时给出可重试的错误态', async () => {
    vi.mocked(fetchLookThrough).mockRejectedValue(new Error('boom'))
    renderTab()

    expect(await screen.findByText('未能取到基金持仓穿透结果')).toBeInTheDocument()
  })

  describe('在手机上', () => {
    it('三张表都换成列表行', async () => {
      vi.mocked(fetchLookThrough).mockResolvedValue(resolved)
      await withMobileViewport(async () => {
        renderTab()
        await screen.findByText('穿透后的个股暴露')
        expect(screen.queryByRole('table')).toBeNull()
      })
    })

    // 经由 stays: a 2.9% position reached through one fund and through four are
    // different risks wearing the same number.
    it('个股行保留占比、金额和「经由」，并能点进那只股票', async () => {
      vi.mocked(fetchLookThrough).mockResolvedValue(resolved)
      await withMobileViewport(async () => {
        renderTab()
        const row = await screen.findByRole('link', { name: /贵州茅台/ })
        expect(row).toHaveAttribute('href', '/assets/600519')
        expect(row).toHaveTextContent('600519 · 经由 110022')
        expect(row).toHaveTextContent('2.93%')
        expect(row).toHaveTextContent('¥2,931')
      })
    })

    // Stacked, the donut and the list are a screen apart, and a donut with
    // nothing tying a slice to a name is decoration.
    it('给每一行一个和扇区同色的点', async () => {
      vi.mocked(fetchLookThrough).mockResolvedValue(resolved)
      await withMobileViewport(async () => {
        const { container } = renderTab()
        await screen.findByRole('link', { name: /贵州茅台/ })
        const dots = container.querySelectorAll('span.rounded-full[style*="background"]')
        expect(dots).toHaveLength(2)
      })
    })

    // The row names two funds and both have pages, so a whole-row link would
    // have to pick one and silently drop the other.
    it('重叠行把两只基金都做成链接，而不是整行指向其中一只', async () => {
      vi.mocked(fetchLookThrough).mockResolvedValue(resolved)
      await withMobileViewport(async () => {
        renderTab()
        await screen.findByText('基金之间的重叠')
        expect(screen.getByRole('link', { name: '110022' })).toHaveAttribute('href', '/assets/110022')
        expect(screen.getByRole('link', { name: '519068' })).toHaveAttribute('href', '/assets/519068')
        expect(screen.getByText(/共同重仓 600519/)).toBeInTheDocument()
      })
    })

    // These holdings are the ones every figure above leaves out, so 「为什么看不
    // 到」 is the whole content of the section and cannot be truncated away.
    it('未能穿透的持仓把原因整句写出来', async () => {
      vi.mocked(fetchLookThrough).mockResolvedValue(resolved)
      await withMobileViewport(async () => {
        renderTab()
        expect(await screen.findByText(/十大重仓仅占该基金净值的 0\.53%/)).toBeInTheDocument()
      })
    })
  })
})

/** Every ancestor of `el` that is a horizontal scroll container. */
function scrollBoxesAbove(el: HTMLElement) {
  const boxes: HTMLElement[] = []
  for (let node = el.parentElement; node; node = node.parentElement) {
    if (node.className.split(/\s+/).includes('overflow-x-auto')) boxes.push(node)
  }
  return boxes
}

/**
 * `Table` already puts every table in its own scroll box, and that box is the
 * one carrying `overscroll-x-contain`.
 *
 * 个股暴露 and 基金之间的重叠 each wrapped `DataTable` in a second
 * `overflow-x-auto`. It could never scroll — `Table`'s box is `w-full`, so
 * nothing ever reaches the outer one's edge — but it left two nested scroll
 * containers where only the inner one says what happens at the end of a swipe.
 */
describe('穿透表格的横向滚动容器', () => {
  it('每张表只有 Table 自己的那一层，没有外面再套一层', async () => {
    vi.mocked(fetchLookThrough).mockResolvedValue(resolved)
    renderTab()
    await screen.findByText('穿透后的个股暴露')

    const tables = screen.getAllByRole('table')
    expect(tables.length).toBeGreaterThanOrEqual(3)
    for (const table of tables) {
      const boxes = scrollBoxesAbove(table)
      expect(boxes).toHaveLength(1)
      // And the one left is Table's own: it is the box that contains the swipe.
      expect(boxes[0].className.split(/\s+/)).toContain('overscroll-x-contain')
    }
  })
})
