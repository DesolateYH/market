/**
 * The source text every mechanical UI guard in this directory reads.
 *
 * Nine of the ten guards declared their own glob and all nine matched `*.tsx`
 * only, so a plain module was invisible to every one of them at once. That is a
 * blind spot for the rules that read the source as text — a native dialog call,
 * a hand-written dropdown element, a bare placeholder string are all things a
 * `.ts` module can carry. It is not a blind spot for the rules that extract class
 * lists from `className=` sites: `components/ui/button-variants.ts` and
 * `lib/severity.ts` are now read, but a `cva` map or a `Record<K, string>` of
 * classes is still not a place those rules look. That second hole is its own
 * problem, not this module's.
 *
 * import.meta.glob rather than node:fs — the app tsconfig has no @types/node,
 * and a test is not a reason to add it. Two calls rather than one brace pattern
 * because Vite has to resolve the pattern statically. Vite leaves the globbing
 * module out of its own results, so this file is the one thing no guard reads —
 * which is why nothing above is written as the literal a rule forbids. The rules
 * read comments too, and every other file pays for that.
 *
 * Only tests import this, so it is not part of the app bundle.
 */
export const SOURCES: Record<string, string> = {
  ...(import.meta.glob('../**/*.ts', { query: '?raw', import: 'default', eager: true }) as Record<string, string>),
  ...(import.meta.glob('../**/*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>),
}

/**
 * A guard is not subject to its own rule: it states what it forbids as a
 * literal, and would otherwise report itself.
 *
 * `.test.ts` and not just `.test.tsx`, now that plain modules are in scope. The
 * harness under `src/test/` is deliberately *not* excused — it is real code that
 * can leak a token or reach for a native dialog like any other module.
 */
export const isTestFile = (path: string) => /\.test\.tsx?$/.test(path)

/** Everything a rule is allowed to judge: app source, guards excluded. */
export const productionSources = () => Object.entries(SOURCES).filter(([path]) => !isTestFile(path))
