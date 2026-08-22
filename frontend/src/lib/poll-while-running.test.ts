import { describe, expect, it } from 'vitest'

import { pollWhileRunning, RUN_POLL_INTERVAL_MS } from './poll-while-running'

describe('pollWhileRunning', () => {
  it('polls while a run is still going', () => {
    expect(pollWhileRunning([{ status: 'completed' }, { status: 'running' }])).toBe(RUN_POLL_INTERVAL_MS)
  })

  it('stops once nothing can change', () => {
    expect(pollWhileRunning([{ status: 'completed' }, { status: 'failed' }])).toBe(false)
  })

  // The whole point: an idle tab on a page of finished runs was issuing 12
  // requests a minute forever.
  it('does not poll an empty or unloaded list', () => {
    expect(pollWhileRunning([])).toBe(false)
    expect(pollWhileRunning(undefined)).toBe(false)
  })

  // The row is written by a background goroutine after the 202, so a status
  // check alone can miss the run entirely.
  it('polls right after a manual trigger, before the run row exists', () => {
    expect(pollWhileRunning([{ status: 'completed' }], true)).toBe(RUN_POLL_INTERVAL_MS)
    expect(pollWhileRunning(undefined, true)).toBe(RUN_POLL_INTERVAL_MS)
  })
})
