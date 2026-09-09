# Working in this repo

What an agent needs that the code does not say. Verification commands, the traps
that produce false results, and the mechanical invariants that will stop a
change before a human sees it.

## Verifying a frontend change

Three commands, **in series**. eslint and vitest starve each other — run
together, vitest goes from 90s to over seven minutes and gets killed.

```
export PATH="/Users/ws.qiu/.nvm/versions/node/v20.20.0/bin:$PATH"
cd frontend && ./node_modules/.bin/tsc -b            # ~30s
./frontend/node_modules/.bin/vitest run --root frontend --fileParallelism=false
cd frontend && ./node_modules/.bin/eslint .          # ~40s
```

- **Node 20 first on PATH.** A non-interactive shell here picks up nvm's node
  v10, which fails `vite`, `tsc` and `npm install` with errors that look like
  code problems (`Cannot find module 'node:path'`).
- **Never `npx vitest`.** npx resolves a different version from its own cache;
  it once reported 79 files and 743 tests failing with errors that read like a
  real regression. Check the `RUN v4.x.x` banner against
  `frontend/node_modules/vitest/package.json` if a wall of red appears.
- **`--fileParallelism=false` or the failures are fiction.** At full
  concurrency the worker pool times out and reports it as failing test files,
  and the timing-dependent page tests (`DashboardPage`'s lazy chart card,
  `WatchlistsPage`'s undo timer) fail spuriously. Serial is 6–9 minutes for
  ~167 files / ~1560 tests.
- `npm` and `npx` are nvm shell functions; a script must call
  `./node_modules/.bin/<tool>` or `command npm`.
- A compound `cd` in one shell call does not persist the way you expect —
  give every command an absolute path, and run python scripts from the repo
  root or they will not find their own files.
- Tailwind v4 fails **silently**: v3 syntax emits no CSS at all. If a change is
  about a class, prove it with `./node_modules/.bin/vite build` and grep
  `frontend/dist/assets/index-*.css` for the escaped class. Two utilities at
  equal specificity are resolved by order in that file, not by which is more
  specific.

## The mechanical invariants

`frontend/src/lib/*.test.ts` holds a dozen rules that read the source as text
and fail on a shape rather than on a behaviour. They exist because each of them
was broken in a dozen places at once. Two shared modules underneath:

- **`source-scan.ts`** — the one declaration of what gets scanned (`.ts` and
  `.tsx`, a guard's own `*.test.*` excluded, the `src/test/` harness *not*
  excluded). A guard that declares its own glob fails `source-scan.test.ts`.
- **`class-lists.ts`** — the one place source text becomes class lists. It sees
  literals, `cn(...)` arguments, templates, ternaries and `Record<K, string>`
  tables. It returns the **union** of an element's classes for rules about a
  combination, and **segments** (grouped by the literal each class was written
  in) for rules about a pairing. Read the wrong one and the rule either misses
  the ternary-arm case or reports a factored-out counterpart.

The rules themselves, in one line each: tables go through `DataTable minWidth`
and a wide one needs a phone presentation; checkboxes go through
`CheckboxField`; a hand-written field carries `max-md:text-base` or iOS zooms
and never zooms back; a palette literal carries a `dark:` counterpart in the
same literal; `prose*` is forbidden (`@tailwindcss/typography` is not
installed — those classes emit nothing); a submit error goes through
`FormError`; nothing `fixed` carries a `backdrop-*`; the session token appears
only next to an `Authorization` header; `<select>`, `confirm()`, a bare
placeholder and a page without a heading all go through their primitive; and a
phone list row's icon button is 44px.

**When a rule fires, read its docstring before working around it.** Each one
names the bug that produced it.

## The phone

The shell is a Capacitor WebView pointed at the production server over plain
http, which has consequences no browser shows you:

- **Not a secure context.** `navigator.clipboard` is `undefined` there. Use
  `lib/copy-text.ts`, which falls back to a staging textarea.
- **`blob:` downloads do nothing.** No `DownloadListener` is set and the bridge
  refuses the scheme. A download button is silently dead in the app.
- **The back gesture is the only navigation.** `mobile/use-android-back.ts`
  closes the topmost open layer before it navigates, and finds that layer in the
  DOM. A Radix layer is found by role; anything hand-rolled must carry
  `data-back-dismissable` and close on Escape through
  `mobile/dismissable-layer.ts`'s `useDismissOnEscape`, which keeps one press to
  one layer.
- **44px, and the phone-only components say it plainly.** Everything under
  `src/mobile/` is mounted only inside an `isMobile` branch, so it writes
  `size-11`, not `max-md:size-11`. Shared primitives use the `max-md:` prefix,
  and a `min-h` where the content can wrap.
- `useIsMobile` asks `(min-width: 768px)` and negates it — the same predicate
  Tailwind compiles `max-md:` to. `window.innerWidth` is a whole number and a
  viewport is not, so the two disagree under zoom.
- `--up` is **red** and `--down` is green: this is a Chinese market. There is no
  success/failure colour pair in the theme.

## Writing tests here

- Append a new `describe` at **top level**. Appending to the end of a file drops
  it inside the last nested `describe`, which has its own `beforeEach` and
  completely different fixture data.
- Assert Tailwind classes by token: `className.split(/\s+/)`, then `toContain`.
  `not.toContain('min-h-11')` matches `max-md:min-h-11`, and
  `not.toContain('max-h-[60vh]')` matches `max-h-[60dvh]`.
- `role="status"` is a live region and does not take its name from its content.
  Assert a skeleton's label with `findByText`.
- Radix menus open on **pointerdown**: `userEvent.setup()` and `await
  user.click`, never `fireEvent.click`. A Radix dropdown and a Sheet open in the
  same page test crash the worker — their focus traps fight — so test menu
  behaviour on the component and let the page test assert only that the phone
  gets a menu rather than N buttons.
- `src/test/viewport.ts`'s `withMobileViewport` sets the width; the matchMedia
  stub in `src/test/setup.ts` answers width queries from it, so both agree.
- A rule with no negative assertion is a rule nobody has tested. Give every
  mechanical rule a case it must catch and a look-alike it must not.

## Deploying

`docker compose --build` on the server takes over ten minutes and the SSH call
carrying it **will** time out. Launch it with `setsid nohup`, then poll
`/tmp/deploy.log` and `/tmp/deploy.done`; do not re-send it. `git push origin
master` goes direct — no proxy.
