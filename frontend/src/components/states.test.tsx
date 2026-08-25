import { describe, expect, it, vi, afterEach } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { AxiosError, AxiosHeaders } from 'axios'
import { EmptyState, ErrorState, PageHeader } from './states'

afterEach(() => cleanup())

/** A rejected request as axios hands it back, with the server's own message. */
function axiosErrorWith(status: number, message: string): AxiosError {
  const error = new AxiosError('Request failed')
  const config = { headers: new AxiosHeaders() }
  error.config = config
  error.response = {
    status,
    statusText: '',
    data: { message },
    headers: {},
    config,
  }
  return error
}

describe('states', () => {
  it('EmptyState shows title and hint', () => {
    render(<EmptyState title="暂无组合" hint="点击右上角新建" />)
    expect(screen.getByText('暂无组合')).toBeInTheDocument()
    expect(screen.getByText('点击右上角新建')).toBeInTheDocument()
  })

  it('ErrorState calls onRetry', async () => {
    const user = userEvent.setup()
    const onRetry = vi.fn()
    render(<ErrorState onRetry={onRetry} />)
    await user.click(screen.getByRole('button', { name: '重试' }))
    expect(onRetry).toHaveBeenCalledOnce()
  })

  // The backend writes its failure messages for this audience — "组合不存在",
  // "行情数据源暂时不可用，请稍后重试". A bare 「加载失败」 throws that away and
  // leaves the user with a retry button and no idea what to retry.
  it('ErrorState shows the reason the server gave', () => {
    render(<ErrorState error={axiosErrorWith(502, '行情数据源暂时不可用，请稍后重试')} />)
    expect(screen.getByText('行情数据源暂时不可用，请稍后重试')).toBeInTheDocument()
  })

  it('ErrorState shows the static context and the reason together', () => {
    render(<ErrorState hint="无法读取该规则" error={axiosErrorWith(502, '数据源超时')} />)
    expect(screen.getByText('无法读取该规则')).toBeInTheDocument()
    expect(screen.getByText('数据源超时')).toBeInTheDocument()
  })

  it('ErrorState does not print the same sentence twice', () => {
    render(<ErrorState hint="组合不存在" error={axiosErrorWith(404, '组合不存在')} />)
    expect(screen.getAllByText('组合不存在')).toHaveLength(1)
  })

  // A 404 answers the same way however many times it is asked. Offering 重试
  // for it is a button that cannot work, on the one screen where the user is
  // already stuck.
  it('ErrorState hides 重试 when retrying cannot change the answer', () => {
    render(<ErrorState error={axiosErrorWith(404, '组合不存在')} onRetry={vi.fn()} />)
    expect(screen.queryByRole('button', { name: '重试' })).not.toBeInTheDocument()
  })

  it.each([
    ['a server fault', 500],
    ['a bad gateway', 502],
    ['rate limiting', 429],
    ['a request timeout', 408],
  ])('ErrorState keeps 重试 for %s', (_label, status) => {
    render(<ErrorState error={axiosErrorWith(status, 'boom')} onRetry={vi.fn()} />)
    expect(screen.getByRole('button', { name: '重试' })).toBeInTheDocument()
  })

  // No response at all is the most retriable case there is.
  it('ErrorState keeps 重试 for a transport failure', () => {
    render(<ErrorState error={new AxiosError('Network Error')} onRetry={vi.fn()} />)
    expect(screen.getByRole('button', { name: '重试' })).toBeInTheDocument()
  })

  it('PageHeader renders title and actions', () => {
    render(<PageHeader title="仪表盘" actions={<button>act</button>} />)
    expect(screen.getByText('仪表盘')).toBeInTheDocument()
    expect(screen.getByText('act')).toBeInTheDocument()
  })

  // The app header names the route on a phone, so the h1 would be the same word
  // twice and 40px of the little vertical room there is. It stays in the document
  // for the heading outline; only the pixels go.
  it('PageHeader hides the title visually on a phone but keeps it readable', () => {
    render(<PageHeader title="仪表盘" />)
    const heading = screen.getByRole('heading', { name: '仪表盘' })
    expect(heading.className).toContain('max-md:sr-only')
  })

  // Pages carry up to a dozen buttons. Wrapped, they build a wall above the
  // content; in one sideways-scrolling line the first two stay put.
  it('PageHeader scrolls its actions sideways on a phone instead of wrapping', () => {
    render(<PageHeader title="组合" actions={<button>act</button>} />)
    const row = screen.getByText('act').parentElement!
    expect(row.className).toContain('max-md:flex-nowrap')
    expect(row.className).toContain('max-md:overflow-x-auto')
    // Without this the buttons compress to fit rather than overflow, and a
    // sideways scroller with nothing to scroll is just a squashed row.
    expect(row.className).toContain('max-md:[&>*]:shrink-0')
  })

  // The route name cannot carry it, so it is the one line that stays visible.
  it('PageHeader keeps the subtitle on a phone', () => {
    render(<PageHeader title="组合" subtitle="共 3 本账" />)
    const subtitle = screen.getByText('共 3 本账')
    expect(subtitle.className).not.toContain('sr-only')
  })
})
