import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { VerdictPanel } from './VerdictPanel'
import { listRunVerdicts, type Verdict } from '@/lib/verdict-api'

vi.mock('@/lib/verdict-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/verdict-api')>('@/lib/verdict-api')
  return { ...actual, listRunVerdicts: vi.fn() }
})

const verdict = (over: Partial<Verdict> = {}): Verdict => ({
  id: 'v1',
  run_id: 'r1',
  code: '110022',
  name: '易方达消费行业股票',
  action: 'trim',
  confidence: 72,
  horizon_days: 20,
  key_assumption: '白酒三季度动销不及预期',
  rationale: '近 3 月跑输同类，资金面持续净流出',
  nav_at_verdict: 2.0,
  verdict_date: '2026-08-12',
  created_at: '2026-08-12T03:00:00Z',
  ...over,
})

function renderPanel() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <VerdictPanel runId="r1" />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('VerdictPanel', () => {
  it('渲染判断、置信度、评估窗口与关键假设', async () => {
    vi.mocked(listRunVerdicts).mockResolvedValue([verdict()])
    renderPanel()

    expect(await screen.findByText('减仓')).toBeInTheDocument()
    expect(screen.getByText('110022')).toBeInTheDocument()
    expect(screen.getByText('置信度 72')).toBeInTheDocument()
    expect(screen.getByText('20 个交易日后评估')).toBeInTheDocument()
    expect(screen.getByText('白酒三季度动销不及预期')).toBeInTheDocument()
  })

  // A judgement whose premise was never stated cannot be reviewed for what it
  // actually got wrong, so the gap is named rather than left blank.
  it('缺关键假设时明说，而不是留白', async () => {
    vi.mocked(listRunVerdicts).mockResolvedValue([verdict({ key_assumption: '' })])
    renderPanel()

    expect(await screen.findByText('未给出关键假设，事后无法复盘它错在哪')).toBeInTheDocument()
  })

  it('说明维持与观察不计入方向准确率', async () => {
    vi.mocked(listRunVerdicts).mockResolvedValue([verdict()])
    renderPanel()

    expect(await screen.findByText(/维持与观察没有方向，不计入方向准确率/)).toBeInTheDocument()
  })

  // Generation is a second AI call that degrades to a warning on the run. A red
  // panel here would blame the report for something that did not affect it.
  it('没有判断时整块不出现，不报错', async () => {
    vi.mocked(listRunVerdicts).mockResolvedValue([])
    const { container } = renderPanel()

    await vi.waitFor(() => expect(container.querySelector('[role="status"]')).toBeNull())
    expect(screen.queryByText('结构化判断')).not.toBeInTheDocument()
  })

  it('取数失败时同样静默隐藏，不打断报告阅读', async () => {
    vi.mocked(listRunVerdicts).mockRejectedValue(new Error('boom'))
    renderPanel()

    await vi.waitFor(() => expect(screen.queryByText('结构化判断')).not.toBeInTheDocument())
  })
})
