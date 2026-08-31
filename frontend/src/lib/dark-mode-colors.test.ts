import { describe, expect, it } from 'vitest'

/**
 * A fixed palette colour has to say what it becomes in the dark.
 *
 * The theme is CSS variables, so `text-foreground` and `bg-card` follow it for
 * free. A literal like `text-emerald-600` does not: #059669 on the dark theme's
 * near-black background is about 3.4:1, under the 4.5:1 a sentence needs — and
 * every one of the offenders this test was written for was a success or warning
 * message, i.e. the text most worth being able to read.
 *
 * Two exemptions, both principled:
 *
 *   - An opacity suffix (`bg-amber-500/10`) is a tint over whatever is behind
 *     it, so it lands the same way in both themes. That is how the app's warning
 *     panels are built and there is nothing to correct.
 *   - A class list that already contains any `dark:` has made the decision
 *     explicitly, which is all this test asks for.
 *
 * Prefer a theme token over a literal where one fits: an unread dot is
 * `bg-primary`, not `bg-indigo-500`, or it stops following the theme the moment
 * the theme changes.
 */
const SOURCES = import.meta.glob('../**/*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

const PALETTE = 'slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose'
/** Opaque palette utilities only — anything with a `/alpha` suffix is a tint. */
const LITERAL = new RegExp(`(?<!:)\\b(?:bg|text|border|ring|from|to|via|fill|stroke|decoration)-(?:${PALETTE})-\\d{2,3}\\b(?!/)`, 'g')
const CLASS_LIST = /className=(?:"([^"]*)"|\{[`'"]([^`'"]*)[`'"]\})/gs

const isTestFile = (path: string) => path.endsWith('.test.tsx')

describe('fixed palette colours', () => {
  it('come with a dark-mode counterpart', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path)) continue
      for (const match of source.matchAll(CLASS_LIST)) {
        const classes = match[1] ?? match[2] ?? ''
        if (classes.includes('dark:')) continue
        const literals = classes.match(LITERAL)
        if (literals) offenders.push(`${path}: ${literals.join(' ')} — add a dark: variant or use a theme token`)
      }
    }
    expect(offenders).toEqual([])
  })

  it('is actually looking at the class lists, not passing on an empty scan', () => {
    const lists = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path))
      .flatMap(([, source]) => [...source.matchAll(CLASS_LIST)])
    expect(lists.length).toBeGreaterThan(500)
  })
})
