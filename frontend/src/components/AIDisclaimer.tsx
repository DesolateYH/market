import { AI_DISCLAIMER } from '@/lib/ai-disclaimer'

/**
 * One line of context under anything an LLM wrote. These surfaces name
 * specific securities and amounts in confident prose; this is a personal
 * research tool, not advice, and the quotes behind it can be stale or wrong.
 */
export function AIDisclaimer({ className = '' }: { className?: string }) {
  return (
    <p className={`mt-6 border-t border-border pt-3 text-xs text-muted-foreground ${className}`}>
      {AI_DISCLAIMER}
    </p>
  )
}
