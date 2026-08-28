/**
 * One event from a streaming answer.
 *
 * `done` carries the same object the endpoint used to return whole, which is why
 * every caller's success path is unchanged: the deltas are additive display, and
 * this is still the result.
 */
export type NDJSONEvent =
  | { type: 'delta'; text: string }
  | { type: 'thought'; text: string }
  | { type: 'done'; result: unknown }
  | { type: 'error'; code?: string; message?: string }

/**
 * Delivers each complete JSON line as it arrives.
 *
 * The tail buffer is the whole point. A network chunk boundary lands wherever it
 * lands — routinely mid-line, and sometimes mid-character — so a line is only
 * handed over once its newline has been seen. `TextDecoder` is given
 * `{stream: true}` for the same reason at the byte level: without it a UTF-8
 * sequence split across two chunks decodes to U+FFFD.
 *
 * A line that will not parse is skipped rather than thrown. The only way to see
 * one is a server writing something malformed, and losing that line is better
 * than discarding the rest of an answer that is otherwise fine.
 */
export async function readNDJSON(res: Response, onEvent: (event: NDJSONEvent) => void): Promise<void> {
  const reader = res.body?.getReader()
  if (!reader) return

  const decoder = new TextDecoder()
  let tail = ''
  for (;;) {
    const { done, value } = await reader.read()
    if (done) break
    tail += decoder.decode(value, { stream: true })
    const lines = tail.split('\n')
    // The last element is either an incomplete line or an empty string; both are
    // correct to hold onto.
    tail = lines.pop() ?? ''
    for (const line of lines) emit(line, onEvent)
  }
  emit(tail, onEvent)
}

function emit(line: string, onEvent: (event: NDJSONEvent) => void): void {
  const trimmed = line.trim()
  if (!trimmed) return
  try {
    onEvent(JSON.parse(trimmed) as NDJSONEvent)
  } catch {
    // Malformed line — see the note above.
  }
}
