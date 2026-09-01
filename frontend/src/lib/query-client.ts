import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query'
import axios from 'axios'
import { toast } from 'sonner'

import { getApiErrorMessage } from './api'

function messageOf(error: unknown): string {
  // getApiErrorMessage covers axios and Error; a bare rejected value is not
  // something to relay verbatim, and "操作失败" reads better than "请求失败"
  // for the mutation path, which is the only one a user triggered on purpose.
  if (error instanceof Error || axios.isAxiosError(error)) return getApiErrorMessage(error)
  return '操作失败，请重试'
}

// A 401 means the interceptor has already cleared the session and started the
// redirect. Announcing "请求失败（401）" on the login page describes something
// the user did not do and cannot act on.
function isSessionExpiry(error: unknown): boolean {
  return axios.isAxiosError(error) && error.response?.status === 401
}

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      retry: 1,
      /**
       * Refetch when the app comes back into view.
       *
       * This was `false` from the commit that first mounted the provider — a
       * boilerplate default rather than a decision — and on a phone it is the
       * wrong one. Switching away and back is how the app is re-entered there,
       * dozens of times a day, and it was the one moment the screen was
       * guaranteed to still be showing whatever it had when the reader left.
       * For a screen made of prices that is not a stale cache, it is a wrong
       * number with no label.
       *
       * Cheap, and not the noisy old behaviour: react-query v5 drives this off
       * `visibilitychange` alone, so it does not fire when a window merely
       * regains keyboard focus, and staleTime above still gates it — leaving
       * and returning inside 30s costs nothing.
       */
      refetchOnWindowFocus: true,
    },
  },
  queryCache: new QueryCache({
    onError: (error) => {
      if (isSessionExpiry(error)) return
      const message = messageOf(error)
      // Keying the toast by its text collapses the repeats: a page polling
      // every 5s raised one per tick, and an outage raised one per query on
      // the same screen. Both are the same fact told several times, on top of
      // the in-page ErrorState already saying it.
      toast.error(message, { id: `query-error:${message}` })
    },
  }),
  mutationCache: new MutationCache({
    /**
     * The dashboard overview is a digest of eight different resources —
     * portfolios, holdings, the trade ledger, notifications, alert rules and
     * events, schedules, report runs. Almost none of the mutations that change
     * those invalidated it, and with staleTime at 30s that is a real window:
     * record a trade, click 仪表盘, and 已实现盈亏 is the total from before it.
     *
     * Doing it centrally rather than at each call site because the list of
     * things the overview aggregates only grows, and the next addition would be
     * forgotten in the same way. One extra refetch of one cheap query per
     * mutation, and only while the dashboard is actually mounted.
     */
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['dashboard'] })
    },
    // Safety net for mutations that don't report failures themselves; the ones
    // that do would otherwise raise two identical toasts for one failure.
    onError: (error, _variables, _onMutateResult, mutation) => {
      if (mutation.options.onError) return
      toast.error(messageOf(error))
    },
  }),
})
