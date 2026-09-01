import { useSyncExternalStore } from 'react'
import { onlineManager } from '@tanstack/react-query'

/**
 * Whether the app currently believes it has a network.
 *
 * Read off react-query's own onlineManager rather than `navigator.onLine`
 * directly. That manager is already the thing deciding whether a query runs at
 * all, whether a retry is paused, and whether a refetch fires on reconnect — so
 * a banner built on the same signal can never tell the reader something the app
 * is not doing. Two independent readings of the network would disagree exactly
 * when it matters, at the edges of a drop.
 */
export function useIsOnline(): boolean {
  return useSyncExternalStore(
    (notify) => onlineManager.subscribe(() => notify()),
    () => onlineManager.isOnline(),
  )
}
