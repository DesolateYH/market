import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'

function messageOf(error: unknown): string {
  if (error && typeof error === 'object' && 'message' in error) return String((error as { message: unknown }).message)
  return '操作失败，请重试'
}

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
  queryCache: new QueryCache({
    onError: (error) => toast.error(messageOf(error)),
  }),
  mutationCache: new MutationCache({
    // Safety net for mutations that don't report failures themselves; the ones
    // that do would otherwise raise two identical toasts for one failure.
    onError: (error, _variables, _onMutateResult, mutation) => {
      if (mutation.options.onError) return
      toast.error(messageOf(error))
    },
  }),
})
