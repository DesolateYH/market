import { describe, expect, it } from 'vitest'

/**
 * Rendered markdown goes through the `markdown` utility, never through `prose`.
 *
 * `prose`, `prose-sm` and `dark:prose-invert` come from
 * @tailwindcss/typography, which this project has never installed — no `@plugin`
 * line in index.css, no entry in package.json. Tailwind emits nothing for a class
 * it does not know, so those attributes were inert, and with Preflight stripping
 * heading sizes, list markers and paragraph margins the AI answers in the debate
 * and ask panels rendered as one undifferentiated block: no bullets, no headings,
 * no space between paragraphs. The failure is silent, which is how it survived —
 * the class name sits right there in the source looking applied.
 *
 * `markdown` is this project's own utility, written for exactly this and already
 * used by every report surface.
 *
 * import.meta.glob rather than node:fs — the app tsconfig has no @types/node,
 * and one test is not a reason to add it.
 */
const SOURCES = import.meta.glob('../**/*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

const isTestFile = (path: string) => path.endsWith('.test.tsx')

/** Every class list in a file: `className="…"`, `'…'`, or a `{`…`}` template. */
function classLists(source: string): string[] {
  const out: string[] = []
  const pattern = /class(?:Name)?=(?:"([^"]*)"|'([^']*)'|\{`([^`]*)`\})/g
  for (const match of source.matchAll(pattern)) {
    out.push(match[1] ?? match[2] ?? match[3] ?? '')
  }
  return out
}

const tokensOf = (list: string) => list.split(/\s+/).filter(Boolean)
const isProse = (token: string) => /^(?:[a-z-]+:)?prose(?:-[a-z0-9]+)*$/.test(token)

describe('rendered markdown', () => {
  it('does not reach for the typography plugin this project does not have', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path)) continue
      for (const list of classLists(source)) {
        const dead = tokensOf(list).filter(isProse)
        if (dead.length > 0) {
          offenders.push(`${path} — ${dead.join(' ')} emits nothing; use the \`markdown\` utility`)
        }
      }
    }
    expect(offenders).toEqual([])
  })

  it('gives every rendered report a markdown container', () => {
    const offenders: string[] = []
    for (const [path, source] of Object.entries(SOURCES)) {
      if (isTestFile(path)) continue
      const renders = (source.match(/<ReactMarkdown[\s>]/g) ?? []).length
      if (renders === 0) continue
      const containers = classLists(source).filter((list) => tokensOf(list).includes('markdown')).length
      if (containers < renders) {
        offenders.push(`${path} — ${renders} <ReactMarkdown>, ${containers} markdown container(s)`)
      }
    }
    expect(offenders).toEqual([])
  })

  it('is actually looking at the markdown surfaces, not passing on an empty scan', () => {
    const renders = Object.entries(SOURCES)
      .filter(([path]) => !isTestFile(path))
      .flatMap(([, source]) => source.match(/<ReactMarkdown[\s>]/g) ?? [])
    expect(renders.length).toBeGreaterThan(3)
  })
})
