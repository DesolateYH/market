/**
 * One line of context under anything an LLM wrote. These surfaces name
 * specific securities and amounts in confident prose; this is a personal
 * research tool, not advice, and the quotes behind it can be stale or wrong.
 */
export function AIDisclaimer({ className = '' }: { className?: string }) {
  return (
    <p className={`mt-6 border-t border-border pt-3 text-xs text-muted-foreground ${className}`}>
      本报告由 AI 依据公开行情与资讯生成，仅供参考，不构成投资建议；数据可能延迟或有误，请自行核实。
    </p>
  )
}
