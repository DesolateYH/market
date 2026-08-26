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
      offset="calc(2rem + var(--sa-top))"
      // And below 600px sonner ignores `offset` entirely in favour of
      // `mobileOffset`, which defaults to 16px — so the fix above never reached
      // the device that actually has a status bar. 3.5rem clears the phone
      // header (h-[calc(3rem+var(--sa-top))]) as well, since a toast landing on
      // top of it hides the only thing naming the current page.
      mobileOffset={{ top: 'calc(3.5rem + var(--sa-top))', right: '1rem', left: '1rem' }}
    />
  )
}
