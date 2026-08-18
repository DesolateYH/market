import { readFileSync } from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'

// Read the stylesheet as text rather than importing it: Tailwind v4 keeps the
// theme in CSS (`@theme`), so there is no config object left to assert against.
// `./src/index.css?raw` would be the tidier route, but the Tailwind Vite plugin
// hands back an empty string for it under the test transform.
//
// The file lives at the repo root rather than in src/ because it needs node
// types, which the app tsconfig deliberately does not ship. Unlike the config
// test it replaces, it is in tsconfig.node.json's include, so it is typechecked.
const css = readFileSync(path.resolve(import.meta.dirname, 'src/index.css'), 'utf8')

describe('theme tokens', () => {
  // 涨红跌绿 is a China-market convention and the opposite of the Western one, so
  // no design system ships it. It is the app's own token, and a restyle or a
  // framework migration is exactly when a token like this gets dropped silently —
  // leaving every gain green and every loss red across the whole app.
  it('exposes the finance up/down semantic colors', () => {
    expect(css).toMatch(/--color-up:\s*hsl\(var\(--up\)\)/)
    expect(css).toMatch(/--color-down:\s*hsl\(var\(--down\)\)/)
  })

  // Both palettes have to define them: the dark theme needs brighter variants, and
  // a missing one resolves to nothing rather than falling back to the light value.
  it('defines up/down in both the light and dark palettes', () => {
    // Match the declaration blocks, not the first mention: `@custom-variant dark`
    // appears above :root, so a plain indexOf('.dark') slices the light block away.
    const light = css.slice(css.indexOf(':root {'), css.indexOf('.dark {'))
    const dark = css.slice(css.indexOf('.dark {'))
    for (const [name, block] of [['light', light], ['dark', dark]] as const) {
      expect(block, `${name} palette is missing --up`).toMatch(/--up:/)
      expect(block, `${name} palette is missing --down`).toMatch(/--down:/)
    }
  })
})
