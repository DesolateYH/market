import { afterEach, describe, expect, it } from 'vitest'
import { act, cleanup, render, screen } from '@testing-library/react'
import { onlineManager } from '@tanstack/react-query'
import { OfflineBar } from './OfflineBar'
import { queryClient } from '@/lib/query-client'

afterEach(() => {
  cleanup()
  act(() => onlineManager.setOnline(true))
})

describe('OfflineBar', () => {
  it('says nothing while there is a network', () => {
    render(<OfflineBar />)
    expect(screen.queryByRole('status')).toBeNull()
  })

  /**
   * A dropped network is the phone's normal weather, and until this existed
   * nothing said so: queries stop, the cache keeps painting the last figures it
   * had, and prices from twenty minutes ago look exactly like prices from now.
   */
  it('says the numbers stopped being current once the network drops', () => {
    render(<OfflineBar />)
    act(() => onlineManager.setOnline(false))

    const bar = screen.getByRole('status')
    expect(bar.textContent).toContain('网络已断开')
    // The promise it makes has to be one the app keeps — see the refetch below.
    expect(bar.textContent).toContain('恢复联网后会自动重新拉取')
  })

  it('goes away again when the network comes back', () => {
    render(<OfflineBar />)
    act(() => onlineManager.setOnline(false))
    expect(screen.getByRole('status')).toBeInTheDocument()

    act(() => onlineManager.setOnline(true))
    expect(screen.queryByRole('status')).toBeNull()
  })

  /**
   * The bar promises a refetch on reconnect and a refresh on returning to the
   * app. Both are query-client defaults, and a bar that outlived either of them
   * would be telling the reader something the app no longer does.
   */
  it('is backed by the defaults it promises', () => {
    const queries = queryClient.getDefaultOptions().queries
    expect(queries?.refetchOnReconnect).not.toBe(false)
    expect(queries?.refetchOnWindowFocus).toBe(true)
    // Bounded: returning to the app inside the stale window costs nothing.
    expect(queries?.staleTime).toBe(30_000)
  })
})
