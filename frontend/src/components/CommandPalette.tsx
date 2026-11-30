import { useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Search, X } from 'lucide-react'
import { listPortfolios } from '@/lib/portfolio-api'
import { useAuth } from '@/components/auth-context'
import { assetCommand, filterCommands, type Command } from '@/lib/command-search'
import { OPEN_COMMAND_PALETTE } from '@/lib/command-palette-open'
import { useIsMobile } from '@/hooks/use-mobile'
import { useViewportHeight } from '@/mobile/use-viewport-height'
import { useDismissOnEscape } from '@/mobile/dismissable-layer'
import { cn } from '@/lib/utils'

const PAGES: Command[] = [
  { id: 'dashboard', label: '仪表盘', to: '/', keywords: 'dashboard home shouye' },
  { id: 'quick', label: '快速分析', to: '/quick-analyze', keywords: 'quick analyze kuaisu fenxi' },
  { id: 'portfolios', label: '组合', to: '/portfolios', keywords: 'portfolios zuhe' },
  { id: 'new-portfolio', label: '新建组合', to: '/portfolios/new', keywords: 'new portfolio xinjian zuhe' },
  { id: 'funds', label: '基金发现', to: '/fund-discovery', keywords: 'fund discovery jijin faxian' },
  { id: 'news', label: '财经资讯', to: '/news', keywords: 'news zixun' },
  { id: 'watchlists', label: '观察名单', to: '/watchlists', keywords: 'watchlist guancha mingdan' },
  { id: 'schedules', label: '调度', to: '/schedules', keywords: 'schedules diaodu cron' },
  { id: 'alerts', label: '告警', to: '/alerts', keywords: 'alerts gaojing' },
  { id: 'alert-events', label: '告警事件', to: '/alert-events', keywords: 'alert events gaojing shijian' },
  { id: 'notifications', label: '通知', to: '/notifications', keywords: 'notifications tongzhi' },
  { id: 'reports', label: '报表', to: '/reports', keywords: 'reports baobiao' },
  { id: 'report-runs', label: '报表运行', to: '/report-runs', keywords: 'report runs baobiao yunxing' },
  { id: 'scorecard', label: '判断记分卡', to: '/verdict-scorecard', keywords: 'verdict scorecard panduan jifenka' },
  { id: 'severe-move', label: '卡异动看板', to: '/severe-move-board', keywords: 'severe move yidong kayidong linjiejia' },
]

// Wrapped in RequireAdmin, which redirects to "/" — offering these to a normal
// user means ⌘K → Enter → dashboard, with no message, looking like the palette
// broke. The sidebar gates them the same way.
const ADMIN_PAGES: Command[] = [
  { id: 'settings', label: '全局设置', to: '/settings', keywords: 'settings shezhi' },
  { id: 'accounts', label: '账号管理', to: '/accounts', keywords: 'accounts zhanghao guanli' },
  { id: 'login-events', label: '访问记录', to: '/login-events', keywords: 'login events fangwen jilu' },
]

/**
 * ⌘K / Ctrl+K jump-to. With a dozen pages and one entry per portfolio, hunting
 * through the sidebar is the slowest part of moving around — which is exactly
 * why it cannot be shortcut-only: on a phone there is no shortcut to press.
 */
export function CommandPalette() {
  const { user } = useAuth()
  const isMobile = useIsMobile()
  // The soft keyboard shrinks only the visual viewport, so it is what the result
  // list has to be measured against — see mobile/use-viewport-height.
  const viewportHeight = useViewportHeight()
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)
  const navigate = useNavigate()
  const inputRef = useRef<HTMLInputElement>(null)

  // Portfolio names are only worth fetching once the palette has been opened.
  const { data: portfolios } = useQuery({
    queryKey: ['portfolios'],
    queryFn: listPortfolios,
    enabled: open,
    staleTime: 60_000,
  })

  useEffect(() => {
    const reset = () => {
      setQuery('')
      setActive(0)
    }
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setOpen((o) => !o)
        reset()
      }
    }
    const onRequest = () => {
      setOpen(true)
      reset()
    }
    window.addEventListener('keydown', onKey)
    window.addEventListener(OPEN_COMMAND_PALETTE, onRequest)
    return () => {
      window.removeEventListener('keydown', onKey)
      window.removeEventListener(OPEN_COMMAND_PALETTE, onRequest)
    }
  }, [])

  useEffect(() => {
    if (open) inputRef.current?.focus()
  }, [open])

  // Escape is handled here rather than on the input: the Android back gesture
  // closes the topmost layer by dispatching Escape at the document, and an
  // input's own handler never sees that. A back swipe out of the palette used to
  // navigate the page away underneath it, or exit the app.
  useDismissOnEscape(open, () => setOpen(false))

  const asset = useMemo(() => assetCommand(query), [query])
  const commands = useMemo<Command[]>(
    () => [
      ...PAGES,
      ...(user?.role === 'admin' ? ADMIN_PAGES : []),
      ...(portfolios ?? []).map((p) => ({
        id: `p-${p.id}`,
        label: p.name,
        to: `/portfolios/${p.id}`,
        group: '组合',
      })),
    ],
    [portfolios, user?.role],
  )
  // Appended after the filter, never inside it: almost any latin word is a
  // plausible ticker, so "news" would otherwise offer /assets/NEWS as the default
  // and Enter would leave the news page unreachable. Last means a page match
  // always wins, and the row is only the default when nothing else matched.
  const matched = filterCommands(query, commands)
  const results = asset ? [...matched, asset] : matched

  if (!open) return null

  const go = (to: string) => {
    setOpen(false)
    navigate(to)
  }

  // A phone opens it against the top edge, not a sixth of the way down. The
  // input autofocuses, so the keyboard is up before the first paint is read, and
  // 15vh of nothing above the panel is 15vh taken off the list below it.
  const listMaxHeight = isMobile && viewportHeight ? Math.max(120, viewportHeight - 140) : undefined

  return (
    <div
      data-testid="command-palette-overlay"
      // Tells the Android back gesture there is a layer to close before it
      // navigates. This overlay has no role and no Radix data-state, so without
      // it `useAndroidBack` could not see the palette at all.
      data-back-dismissable
      // px-4 so the panel does not sit flush against both edges of a phone.
      className={cn(
        'fixed inset-0 z-50 flex items-start justify-center bg-black/40 px-4',
        'pt-[calc(0.5rem+var(--sa-top))] md:pt-[15vh]',
      )}
      onClick={() => setOpen(false)}
    >
      <div
        className="w-full max-w-lg overflow-hidden rounded-lg border border-border bg-card shadow-lg"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center gap-2 border-b border-border px-3">
          <Search className="h-4 w-4 shrink-0 text-muted-foreground" />
          <input
            ref={inputRef}
            value={query}
            placeholder="跳转到页面或组合…"
            aria-label="跳转到页面或组合"
            // 16px on a phone: iOS zooms the whole page on focusing anything
            // smaller and never zooms back out. Every shared input already does
            // this; this one is hand-written and was missed.
            className="h-11 w-full bg-transparent text-sm outline-hidden max-md:text-base"
            onChange={(e) => {
              setQuery(e.target.value)
              setActive(0)
            }}
            onKeyDown={(e) => {
              // Escape is handled at the window, so a dispatched one works too.
              if (e.key === 'ArrowDown') {
                e.preventDefault()
                setActive((i) => Math.min(i + 1, results.length - 1))
              }
              if (e.key === 'ArrowUp') {
                e.preventDefault()
                setActive((i) => Math.max(i - 1, 0))
              }
              if (e.key === 'Enter' && results[active]) go(results[active].to)
            }}
          />
          {/* The backdrop is the desktop's dismiss. On a phone the keyboard
              covers most of it and there is no Escape key to fall back on. */}
          {isMobile ? (
            <button
              type="button"
              aria-label="关闭"
              onClick={() => setOpen(false)}
              className="-mr-1 inline-flex size-9 max-md:size-11 shrink-0 items-center justify-center rounded-md text-muted-foreground active:bg-accent"
            >
              <X className="size-4" />
            </button>
          ) : null}
        </div>
        <ul
          className="max-h-72 overflow-y-auto py-1"
          // Measured against the visual viewport on a phone so the last row sits
          // above the keyboard rather than behind it; 140px is the input row plus
          // the panel's own chrome and the top inset.
          style={listMaxHeight ? { maxHeight: listMaxHeight } : undefined}
        >
          {results.length === 0 && <li className="px-4 py-6 text-center text-sm text-muted-foreground">没有匹配项</li>}
          {results.map((c, i) => (
            <li key={c.id}>
              <button
                type="button"
                onMouseEnter={() => setActive(i)}
                onClick={() => go(c.to)}
                className={cn(
                  'flex w-full items-center justify-between gap-2 px-4 py-2 text-left text-sm',
                  'max-md:min-h-11',
                  i === active ? 'bg-accent text-accent-foreground' : 'text-foreground',
                )}
              >
                {c.label}
                {c.group && <span className="text-xs text-muted-foreground">{c.group}</span>}
              </button>
            </li>
          ))}
        </ul>
      </div>
    </div>
  )
}
