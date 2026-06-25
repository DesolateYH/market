import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor, act, cleanup } from '@testing-library/react'
import { setToken } from '@/lib/auth-token'
import { TaskCenterProvider } from './task-center-provider'
import { useTaskCenter } from './task-center-context'

// Controllable EventSource mock
class MockEventSource {
  static last: MockEventSource | null = null
  url: string
  listeners: Record<string, ((e: MessageEvent) => void)[]> = {}
  closed = false
  constructor(url: string) {
    this.url = url
    MockEventSource.last = this
  }
  addEventListener(type: string, cb: (e: MessageEvent) => void) {
    ;(this.listeners[type] ??= []).push(cb)
  }
  emit(type: string, data: unknown) {
    for (const cb of this.listeners[type] ?? []) cb({ data: JSON.stringify(data) } as MessageEvent)
  }
  close() {
    this.closed = true
  }
}

function Probe() {
  const { tasks } = useTaskCenter()
  return <div data-testid="count">{tasks.length}</div>
}

beforeEach(() => {
  // 任务流需要登录态，否则 provider 不会建立 EventSource。
  setToken('test-token')
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  setToken(null)
})

describe('TaskCenterProvider', () => {
  it('loads snapshot then upserts task events', async () => {
    vi.stubGlobal('EventSource', MockEventSource as unknown as typeof EventSource)
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: async () => ({ tasks: [] }),
      } as unknown as Response),
    )

    render(
      <TaskCenterProvider>
        <Probe />
      </TaskCenterProvider>,
    )
    await waitFor(() => expect(MockEventSource.last).not.toBeNull())

    act(() => {
      MockEventSource.last!.emit('task', {
        id: 'a',
        type: 'portfolio_analysis',
        label: 'x',
        status: 'running',
        created_at: 1,
        can_retry: false,
      })
    })
    await waitFor(() => expect(screen.getByTestId('count').textContent).toBe('1'))
  })

  it('replaces tasks from a snapshot event and removes on removed event', async () => {
    vi.stubGlobal('EventSource', MockEventSource as unknown as typeof EventSource)
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: async () => ({ tasks: [] }),
      } as unknown as Response),
    )

    render(
      <TaskCenterProvider>
        <Probe />
      </TaskCenterProvider>,
    )
    await waitFor(() => expect(MockEventSource.last).not.toBeNull())

    act(() => {
      MockEventSource.last!.emit('snapshot', {
        tasks: [
          { id: 'a', type: 'portfolio_analysis', label: 'x', status: 'running', created_at: 1, can_retry: false },
          { id: 'b', type: 'quick_analysis', label: 'y', status: 'queued', created_at: 2, can_retry: false },
        ],
      })
    })
    await waitFor(() => expect(screen.getByTestId('count').textContent).toBe('2'))

    act(() => {
      MockEventSource.last!.emit('removed', { id: 'a' })
    })
    await waitFor(() => expect(screen.getByTestId('count').textContent).toBe('1'))
  })

  it('closes the EventSource on unmount', async () => {
    vi.stubGlobal('EventSource', MockEventSource as unknown as typeof EventSource)
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: async () => ({ tasks: [] }),
      } as unknown as Response),
    )

    const { unmount } = render(
      <TaskCenterProvider>
        <Probe />
      </TaskCenterProvider>,
    )
    await waitFor(() => expect(MockEventSource.last).not.toBeNull())
    const es = MockEventSource.last!
    unmount()
    expect(es.closed).toBe(true)
  })
})
