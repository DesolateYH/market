export type Command = {
  id: string
  label: string
  to: string
  /** Latin aliases (english + pinyin) so the palette is usable without an IME. */
  keywords?: string
  group?: string
}

/**
 * Substring filter over label + keywords, prefix matches first. Deliberately
 * not fuzzy: with a couple of dozen entries, fuzzy matching mostly produces
 * confident-looking wrong answers.
 */
export function filterCommands(query: string, commands: Command[]): Command[] {
  const q = query.trim().toLowerCase()
  if (q === '') return commands

  const scored: { command: Command; rank: number }[] = []
  for (const command of commands) {
    const label = command.label.toLowerCase()
    const keywords = (command.keywords ?? '').toLowerCase()
    const inLabel = label.indexOf(q)
    const inKeywords = keywords.indexOf(q)
    if (inLabel < 0 && inKeywords < 0) continue
    // 0 = label prefix, 1 = label elsewhere, 2 = keywords only.
    const rank = inLabel === 0 ? 0 : inLabel > 0 ? 1 : 2
    scored.push({ command, rank })
  }
  return scored.sort((a, b) => a.rank - b.rank).map((s) => s.command)
}
