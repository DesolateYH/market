import { NavLink } from 'react-router-dom'
import { BellRing, Briefcase, LayoutDashboard, MoreHorizontal, Sparkles } from 'lucide-react'
import { openAssistant } from '@/lib/assistant-open'
import { cn } from '@/lib/utils'

const tabs = [
  { to: '/', label: '仪表盘', icon: LayoutDashboard, end: true },
  { to: '/portfolios', label: '组合', icon: Briefcase, end: false },
  { to: '/alerts', label: '告警', icon: BellRing, end: false },
  { to: '/more', label: '更多', icon: MoreHorizontal, end: false },
]

function Tab({ to, label, icon: Icon, end }: (typeof tabs)[number]) {
  return (
    <NavLink
      to={to}
      end={end}
      className="group flex flex-1 select-none flex-col items-center justify-center gap-1 pt-1.5 pb-1"
    >
      {({ isActive }) => (
        <>
          {/* The current tab is a filled shape, not a recoloured glyph. Twenty
              pixels of indigo at the bottom edge of a screen full of numbers is
              not something the eye finds without reading the labels; a pill is.
              It also gives the press something to land on — `group-active`
              below — which a bare icon cannot show. */}
          <span
            data-testid="tab-indicator"
            className={cn(
              'flex h-7 w-12 items-center justify-center rounded-full transition-colors duration-200',
              isActive ? 'bg-primary/12 text-primary' : 'text-muted-foreground group-active:bg-accent',
            )}
          >
            <Icon className="size-5" strokeWidth={isActive ? 2.4 : 2} />
          </span>
          <span className={cn('text-[10px] leading-none transition-colors', isActive ? 'font-medium text-primary' : 'text-muted-foreground')}>
            {label}
          </span>
        </>
      )}
    </NavLink>
  )
}

/**
 * The phone's primary navigation: four routes plus the assistant.
 *
 * The assistant sits in the middle and breaks the bar's top edge, the way the
 * compose action does in most Chinese finance apps. It earns that spot because it
 * is how you record a trade by talking — "今天买了 5000 块沪深 300" — which is the
 * one thing this app gets asked to do on a phone rather than at a desk. The other
 * ten pages reach the reader through `/more`.
 *
 * `var(--sa-bottom)` keeps the labels clear of the gesture bar. Android
 * 16 draws the app edge to edge whether or not it asks to. The horizontal pair
 * is for landscape: nothing locks the orientation, and a bar pinned to
 * `inset-x-0` otherwise puts its first tab under the camera cutout.
 *
 * The background is opaque, and that is load-bearing rather than a style choice —
 * it used to be `bg-background/80 backdrop-blur-xl` and the whole bar vanished on
 * every tab press in the Android shell. See lib/fixed-backdrop-blur.test.ts for
 * why a viewport-pinned backdrop filter cannot survive a scripted scroll there.
 */
export function BottomNav() {
  return (
    <nav
      aria-label="主导航"
      className="fixed inset-x-0 bottom-0 z-40 border-t border-border/60 bg-background pb-[var(--sa-bottom)] pl-[var(--sa-left)] pr-[var(--sa-right)]"
    >
      <div className="relative flex h-14 items-stretch">
        <Tab {...tabs[0]} />
        <Tab {...tabs[1]} />

        {/* Holds the width the raised button floats over, so the four tabs stay
            evenly spaced instead of bunching around it. */}
        <div className="w-16 shrink-0" aria-hidden />

        <Tab {...tabs[2]} />
        <Tab {...tabs[3]} />

        <button
          type="button"
          onClick={openAssistant}
          aria-label="AI 助手"
          // `ring-background` punches the button out of the bar instead of
          // letting it float on top of a translucent strip: without the ring the
          // blurred page shows through the gap and the two shapes merge.
          className="absolute left-1/2 top-0 flex size-13 -translate-x-1/2 -translate-y-[38%] items-center justify-center rounded-full bg-primary text-primary-foreground shadow-lg shadow-primary/30 ring-4 ring-background transition-transform active:scale-90"
        >
          <Sparkles className="size-6" />
        </button>
      </div>
    </nav>
  )
}
