/**
 * The assistant's conversation lives only in this browser.
 *
 * Not persisted server-side on purpose: a chat log would need a retention period, a
 * delete path and a position on whether it belongs in a backup, and none of that buys
 * anything for a drawer whose job is finishing one piece of data entry.
 */
const STORAGE_KEY = 'assistant-history'

/** Kept in step with application.MaxAssistantHistoryTurns. */
export const ASSISTANT_HISTORY_TURNS = 6

export type ChatMessage = { role: 'user' | 'assistant'; content: string }

function isChatMessage(value: unknown): value is ChatMessage {
  if (!value || typeof value !== 'object') return false
  const candidate = value as { role?: unknown; content?: unknown }
  return (
    (candidate.role === 'user' || candidate.role === 'assistant') &&
    typeof candidate.content === 'string'
  )
}

export function loadHistory(): ChatMessage[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw) as unknown
    // Anything else in there was written by something else; treat it as no history
    // rather than letting it break the drawer open.
    if (!Array.isArray(parsed) || !parsed.every(isChatMessage)) return []
    return parsed
  } catch {
    return []
  }
}

export function saveHistory(messages: ChatMessage[]): void {
  // Trimmed here rather than at send time, so the stored copy and the sent copy are
  // the same thing and the drawer never shows more than it would send.
  const kept = messages.slice(-ASSISTANT_HISTORY_TURNS * 2)
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(kept))
  } catch {
    // Private mode or a full quota: the drawer still works, it just forgets.
  }
}

export function clearHistory(): void {
  try {
    localStorage.removeItem(STORAGE_KEY)
  } catch {
    // Nothing to do — the in-memory conversation is the caller's own state.
  }
}
