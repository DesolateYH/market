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
  root or they will not find their own files. A backgrounded command does not
  inherit an earlier call's cwd at all.
- **Parallel agents work, partitioned by file.** One working tree, disjoint
  file sets, and each agent runs only its own test files — a directory run is
  enough to starve the others. Expect `tsc -b` to report errors from somebody
  else's in-flight edit; read the paths before believing them.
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
placeholder and a page without a heading all go through their primitive; a
phone list row's icon button is 44px; and a 36px square in a file the desktop
shares carries a `max-md:` grow on **both** axes.

**When a rule fires, read its docstring before working around it.** Each one
names the bug that produced it.

Two holes worth knowing before you trust a green run:

- **A box whose width is implicit is invisible to every one of them.**
  `inline-flex h-9 … px-2` around an icon is a 34–40px target that no scan for
  a *square* can see, because there is no width token to read. Three such
  controls shipped short. If you size a box from its padding, nothing will
  catch it — write the box down.
- **The session-token rule is weaker than its name.** It gates on the word
  `Authorization` appearing on the line, not on the value reaching a header, so
  renaming a key defeats it. `DEFERRED.md` has the seven shapes that pass. Treat
  "the token only goes in a header" as a convention, not as an enforced fact.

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
- **`src/mobile/` is where a component is filed, not where it renders.** The
  phone header is the `isMobile` branch of `AppLayout` built from the same
  modules the desktop header mounts, and `CommandPalette` has a branch that
  exists only on a phone. Judging a touch target by its directory misses both.
- **Grow both axes.** `max-md:h-11` beside `h-9 w-9` is a 36×44 control.
  `cn` is `twMerge`, so passing `max-md:h-11` at a call site *removes* the
  variant's `max-md:h-10` rather than racing it in the stylesheet.
- **A full-bleed `-mx-4` list dies inside anything that clips.** `ListSection`
  cancels the shell's `px-4` so its dividers reach both edges; put it in a box
  with `overflow-x-auto` and the left 16px is cut off and unreachable, because
  `scrollLeft` cannot go negative. `Table` already opens its own scroller —
  a second one around it is either dead or actively wrong.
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

## The +100% line, and scoring somebody's calls

`卡异动看板` came out of checking a trading blogger's group chat against daily
bars. The formula and its limits are written in `domain/severe_move.go`; what
follows is what that round got wrong before it got there. The write-up, with
every number, is `docs/research/2026-11-30-blogger-calls-analysis-summary.md`.

- **Check the computation against the exchange's notices, not against a second
  calculation.**
  `np-anotice-stock.eastmoney.com/api/security/ann?stock_list=<code>&ann_type=A&page_size=30&page_index=1&sr=-1&client_source=web&f_node=0&s_node=0`
  lists a stock's notices by date; a trigger appears the next trading day as
  `股票交易严重异常波动…公告`. For 北纬科技, 华东重机 and 真视通 in 2026-11 every
  trigger the formula produced has its notice and no notice lacks a trigger —
  ten of them, eight being the three-day ±20% kind the board does not compute.
- **Staying under the line does not buy a limit-up the next day.** The blogger
  priced these as "limit-up if it holds, limit-down if it fails". The next day's
  line is only a few points away: +5.5% for 华东重机 had it held on 11-25, +7.9%
  and then +3.6% for 真视通, which closed against both. Failing did mean a
  limit-down open, twice. The upside is `next_headroom_pct`, not +10%.
- **A figure quoted in the morning assumes a flat index.** 华东重机's line on
  2026-11-25 was 9.14 (+2.11%) with 深证A指 flat and 8.99 once the index had
  fallen 3.45%; it closed at 8.99 and triggered by a tenth of a fen.
- **Before calling a criterion unreproducible, find the rule it paraphrases.**
  「卡异动」 appeared 17 times in the chat and was quantified once, and that count
  was taken as proof nothing could be computed. The two figures given
  beforehand — 「2个点」 and 「4个点空间」 — are the flat-index line to a tenth of a
  point (+2.11%, +4.33%).
- **Four trading days of calls measure the tape, not the caller.** 27 calls, 14
  right: the 95% interval is 34–69%. Ten were about one stock, two pairs were
  one call repeated within the hour, and on 11-23 five of the six names
  mentioned went limit-up, the bearish calls included.
- **Fix the grading standard before grading.** The first pass scored a vague
  「会拉升」 on the intraday high and a specific 「断板」 on the close, then reported
  that vaguer calls were more accurate. The pattern was the two standards.
- **A posted plan is not what the person does.** Set each call beside the trade
  that followed. All six positions opened inside the record were closed on the
  next trading day whatever had been forecast, and five times the order went
  against what had been posted — once before the open that was supposed to
  decide it.
- **A chat export's timestamp can be the moment this machine received the
  message.** Every message that arrived while the QQ client was closed carried
  the minute it was reopened, and the rendered `.md` listed each such batch
  newest-first. `seq` was the send order. Read top to bottom, a call made
  before 10:00 looked like one made that evening.
- **A summary of subagent reports drops their caveats.** The report that
  verified prices said its hit rate covered four trading days and that one hit
  was scored on an intraday high; the summary quoted the rate without either
  sentence. Read a report's caveats before quoting its headline number.
- `ScoreVerdict` settles direction only, so none of these calls can be imported
  as verdicts yet — `DEFERRED.md` §12.

## Deploying

`docker compose --build` on the server takes over ten minutes and the SSH call
carrying it **will** time out. Launch it with `setsid nohup`, then poll
`/tmp/deploy.log` and `/tmp/deploy.done`; do not re-send it. `git push origin
master` goes direct — no proxy.
