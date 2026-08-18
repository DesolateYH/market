/** One code parsed out of a pasted block, with whatever followed it as a note. */
export type PastedWatchItem = { code: string; note: string }

export type PastedWatchlist = {
  items: PastedWatchItem[]
  /** Codes already in the list, so clearing the box does not look like a silent add. */
  duplicates: string[]
  /** Entries that repeated inside the paste itself; the first one wins. */
  repeated: string[]
}

/**
 * parseWatchlistPaste reads a block of codes into watchlist items.
 *
 * Adding a screener's output one code at a time is the friction this removes, so
 * the separators are whatever a screener, a spreadsheet or a chat message would
 * hand over: newlines, commas (both widths), semicolons and tabs.
 *
 * A space is NOT a separator between entries — it separates a code from its note,
 * which is what makes `110022 消费` work. One entry per line is therefore the way
 * to paste notes; a single line of space-separated codes reads as one code with a
 * very long note, and would be worse to guess at either way.
 *
 * The code is upper-cased to match domain.NormalizeCode, so `sh600519` and
 * `SH600519` do not both get added.
 */
export function parseWatchlistPaste(raw: string, existing: string[] = []): PastedWatchlist {
  const seen = new Set(existing.map((code) => code.trim().toUpperCase()))
  const inPaste = new Set<string>()
  const items: PastedWatchItem[] = []
  const duplicates: string[] = []
  const repeated: string[] = []

  for (const entry of raw.split(/[\n\r,，;；\t]+/)) {
    const trimmed = entry.trim()
    if (!trimmed) continue
    const space = trimmed.search(/\s/)
    const code = (space === -1 ? trimmed : trimmed.slice(0, space)).toUpperCase()
    const note = space === -1 ? '' : trimmed.slice(space).trim()
    if (seen.has(code)) {
      // Reported once however many times it appears.
      if (!duplicates.includes(code)) duplicates.push(code)
      continue
    }
    if (inPaste.has(code)) {
      if (!repeated.includes(code)) repeated.push(code)
      continue
    }
    inPaste.add(code)
    items.push({ code, note })
  }
  return { items, duplicates, repeated }
}
