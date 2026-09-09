/**
 * The one place a mechanical UI guard turns source text into class lists.
 *
 * Four rules in this directory each carried their own literal-only pattern —
 * a quote had to follow the attribute — so all four were blind to the same two
 * shapes at once: the 108 `cn(...)` call sites, and every `Record<K, string>`
 * table of classes. A rule that cannot see the call it is written about does not
 * fail. It reports nothing, the suite goes green, and the rule reads as enforced
 * while covering a shrinking fraction of the app; the backdrop-filter rule could
 * not even see the multi-argument bar whose blank-on-scroll bug produced it.
 *
 * Two deliberate choices, both of which the guards depend on:
 *
 *   - One element is one list, and also a list of segments. The union is what a
 *     rule about a *combination* needs: `fixed` in one `cn(...)` argument with a
 *     backdrop filter in another is the bug, and splitting would miss it. But a
 *     rule about a *pairing* must not read the union, or a `dark:` token anywhere
 *     in the call excuses every bare colour in it — including the one in the
 *     other arm of a ternary, which is a different element state entirely.
 *     `segments` keeps that grouping for the rules that need it.
 *   - A class table is one list per entry. Entries are alternative states of one
 *     element, so unioning them would let the entry that got its `dark:` pairing
 *     right excuse the one that did not.
 *
 * What it still does not see: a `cva` map (`components/ui/button-variants.ts`),
 * a class table with no `Record<K, string>` annotation, a class list built by
 * string concatenation or returned from a function, and the pairing between an
 * interpolated identifier and the template around it — an entry pulled in by
 * `${TABLE[k]}` is judged on its own, never together with the literal beside it.
 */

export type ClassList = {
  /** Offset of the attribute or table entry, so a rule can pair a list with the tag above it. */
  index: number
  /** Every class the element gets, space-joined, for the rules that match on text. */
  classes: string
  tokens: string[]
  /**
   * The same tokens, still grouped by the literal they were written in.
   *
   * A rule about a *combination* wants the union: `fixed` in one argument and a
   * backdrop filter in another is the bug. A rule about a *pairing* wants these:
   * a colour and its `dark:` counterpart are written together, in one arm of one
   * ternary, and a counterpart in the other arm excuses nothing.
   */
  segments: string[][]
}

/** Also matches the tail of `headerClassName=` and friends, which are class lists too. */
const ATTRIBUTE = /class(?:Name)?=/g

/**
 * A `Record<K, string>` that is being assigned an object literal.
 *
 * The gap before the `=` admits a `Partial<…>` closer and a `satisfies` clause
 * and nothing else. It was `[^=]*` for a moment, which will happily start at a
 * `Record<K, string>` field inside an interface and run through the closing
 * brace to the next real table's `=` — swallowing every string in between as if
 * it were a class.
 */
const TABLE = /Record<[^<>]*,\s*string>[>\s]*(?:satisfies\s+[\w.<>[\]]+\s*)?=\s*\{/g

/** A property whose value is a single-line string literal; a ternary contributes both arms. */
const ENTRY = /:\s*(?:'([^'\n]*)'|"([^"\n]*)"|`([^`\n]*)`)/g

/**
 * A table value is only a class list if every token could be a utility and at
 * least one carries a utility's punctuation. Label tables outnumber class tables
 * in this app, and a label judged as classes is a violation reported against a
 * string no browser ever sees. The cost is that a table of bare one-word classes
 * is skipped, which is cheaper than the reverse.
 */
const TOKEN = /^-?[a-z[(&@][^\s]*$/
const UTILITY_SHAPED = /[-:[]/

function looksLikeClasses(value: string): boolean {
  const tokens = value.split(/\s+/).filter(Boolean)
  if (tokens.length === 0) return false
  return tokens.every((t) => TOKEN.test(t)) && tokens.some((t) => UTILITY_SHAPED.test(t))
}

/** Reads a quoted string, stopping at a newline so an unterminated quote cannot swallow the file. */
function readQuoted(source: string, at: number): { text: string; end: number } {
  const quote = source[at]
  let text = ''
  let i = at + 1
  while (i < source.length && source[i] !== quote && source[i] !== '\n') {
    if (source[i] === '\\') {
      i += 2
      continue
    }
    text += source[i]
    i += 1
  }
  return { text, end: i + 1 }
}

/** Literal chunks of a template; each `${…}` is scanned as code, so a ternary inside it counts. */
function readTemplate(source: string, at: number): { chunks: string[]; end: number } {
  const chunks: string[] = []
  let text = ''
  let i = at + 1
  while (i < source.length && source[i] !== '`') {
    if (source[i] === '\\') {
      i += 2
      continue
    }
    if (source[i] === '$' && source[i + 1] === '{') {
      chunks.push(text)
      text = ''
      const inner = readExpression(source, i + 1)
      chunks.push(...inner.chunks)
      i = inner.end
      continue
    }
    text += source[i]
    i += 1
  }
  chunks.push(text)
  return { chunks, end: i + 1 }
}

/**
 * Every string literal in the brace-delimited expression starting at `at`.
 *
 * Comments are skipped rather than read: a class named in one is not applied to
 * anything, and an apostrophe in prose would otherwise open a string literal and
 * swallow the rest of the argument list.
 */
function readExpression(source: string, at: number): { chunks: string[]; end: number } {
  const chunks: string[] = []
  let depth = 0
  let i = at
  while (i < source.length) {
    const ch = source[i]
    if (ch === '{') {
      depth += 1
      i += 1
      continue
    }
    if (ch === '}') {
      depth -= 1
      i += 1
      if (depth <= 0) break
      continue
    }
    if (ch === '"' || ch === "'") {
      const quoted = readQuoted(source, i)
      chunks.push(quoted.text)
      i = quoted.end
      continue
    }
    if (ch === '`') {
      const template = readTemplate(source, i)
      chunks.push(...template.chunks)
      i = template.end
      continue
    }
    if (ch === '/' && source[i + 1] === '/') {
      const line = source.indexOf('\n', i)
      i = line === -1 ? source.length : line + 1
      continue
    }
    if (ch === '/' && source[i + 1] === '*') {
      const close = source.indexOf('*/', i)
      i = close === -1 ? source.length : close + 2
      continue
    }
    i += 1
  }
  return { chunks, end: i }
}

const asList = (index: number, chunks: string[]): ClassList | null => {
  const segments = chunks.map((chunk) => chunk.split(/\s+/).filter(Boolean)).filter((s) => s.length > 0)
  const tokens = segments.flat()
  return tokens.length === 0 ? null : { index, classes: tokens.join(' '), tokens, segments }
}

/**
 * Every class list in a file: all the attributes, then all the class tables.
 *
 * Not in source order — the two passes are concatenated, so a table above an
 * attribute still comes after it. A rule that pairs a list with the tag above it
 * by taking the first list past that offset (`ios-zoom`) can therefore reach
 * past a nearer table. No tag in this app sits close enough to a table for that
 * to happen; sort by `index` here if one ever does.
 */
export function classLists(source: string): ClassList[] {
  const lists: ClassList[] = []

  for (const attribute of source.matchAll(ATTRIBUTE)) {
    const index = attribute.index
    const at = index + attribute[0].length
    const opener = source[at]
    let chunks: string[] = []
    if (opener === '"' || opener === "'") chunks = [readQuoted(source, at).text]
    else if (opener === '`') chunks = readTemplate(source, at).chunks
    else if (opener === '{') chunks = readExpression(source, at).chunks
    const list = asList(index, chunks)
    if (list) lists.push(list)
  }

  for (const table of source.matchAll(TABLE)) {
    const body = readExpression(source, table.index + table[0].length - 1)
    const text = source.slice(table.index, body.end)
    for (const entry of text.matchAll(ENTRY)) {
      const value = entry[1] ?? entry[2] ?? entry[3] ?? ''
      if (!looksLikeClasses(value)) continue
      const list = asList(table.index + entry.index, [value])
      if (list) lists.push(list)
    }
  }

  return lists
}
