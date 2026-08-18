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

/**
 * assetCommand turns a query that looks like a security code into a jump to its
 * detail page.
 *
 * That page gathers the quote, every book holding it, the fund's own disclosure,
 * the ledger, the judgement history and the news — and the palette could not
 * reach it, because every route there went through finding the code in a table
 * first.
 *
 * The shape test is deliberately narrow: letters, digits, dot, caret and colon,
 * two characters or more. A Chinese query is a page name, and a query with a
 * space is a phrase — offering either as a code would put a bogus 「标的详情 组合」
 * row under half the searches anyone types.
 */
export function assetCommand(query: string): Command | null {
  const code = query.trim().toUpperCase()
  if (code.length < 2 || !/^[A-Z0-9.^:]+$/.test(code)) return null
  return { id: `asset-${code}`, label: `标的详情 ${code}`, to: `/assets/${code}`, group: '标的' }
}
