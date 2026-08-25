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
  return (
    <Toaster
      theme={resolvedTheme}
      richColors
      closeButton
      position="top-right"
      // sonner's default 32px offset is measured from the top of the viewport,
      // which inside an edge-to-edge Android WebView is behind the status bar.
      // A non-number offset is passed through as a raw CSS value, so calc() with
      // the inset works; the inset is 0 in a browser, leaving 2rem as before.
      offset="calc(2rem + env(safe-area-inset-top))"
    />
  )
}
