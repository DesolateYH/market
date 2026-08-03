import { Toaster } from 'sonner'
import { useTheme } from '@/components/theme-context'

/**
 * sonner defaults to its light palette, so on a dark page every save
 * confirmation and every error arrived as a white card. It takes a `theme`
 * prop; it just needs to be inside the provider to read one, which is why this
 * is a component rather than a line in main.tsx.
 */
export function ThemedToaster() {
  const { resolvedTheme } = useTheme()
  return <Toaster theme={resolvedTheme} richColors closeButton position="top-right" />
}
