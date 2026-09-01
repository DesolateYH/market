import { WifiOff } from 'lucide-react'
import { useIsOnline } from '@/hooks/use-online'

/**
 * OfflineBar says the numbers on screen stopped being current.
 *
 * A dropped network is the phone's normal weather — a lift, a tunnel, a train —
 * and until now nothing said so. Queries quietly stop, the cache keeps painting
 * the last figures it had, and a page of prices from twenty minutes ago is
 * indistinguishable from a page of prices from now. That is the one kind of
 * staleness this app cannot afford to leave unlabelled.
 *
 * Outside every page, under the header, for the same reasons as the passphrase
 * banner: it is about the whole app rather than the route, and the header is the
 * element carrying the status-bar inset, so anything above it would run beneath
 * the clock.
 *
 * It promises a refetch on reconnect because that is what actually happens —
 * react-query's own online manager is the signal behind both this bar and the
 * refetch, so the two cannot disagree.
 */
export function OfflineBar() {
  const online = useIsOnline()
  if (online) return null
  return (
    <div
      // A live region rather than an alert: the network coming and going is not
      // an error the reader caused, and an assertive announcement would cut off
      // whatever they were listening to on every lift ride.
      role="status"
      className="flex items-center gap-2 border-b border-amber-300 bg-amber-50 px-4 py-2 text-sm text-amber-900 dark:border-amber-500/40 dark:bg-amber-950/40 dark:text-amber-200"
    >
      <WifiOff aria-hidden className="size-4 shrink-0" />
      <span>网络已断开，页面上的数字停在断开之前；恢复联网后会自动重新拉取。</span>
    </div>
  )
}
