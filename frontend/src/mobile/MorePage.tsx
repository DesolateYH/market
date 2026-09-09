import { Link } from 'react-router-dom'
import { ChevronRight, Palette, User } from 'lucide-react'
import { useAuth } from '@/components/auth-context'
import { BuildInfo } from '@/components/BuildInfo'
import { ModelBadge } from '@/components/ModelBadge'
import { ThemeToggle } from '@/components/ThemeToggle'
import { Skeleton } from '@/components/ui/skeleton'
import { moreGroups, type NavItem } from '@/lib/nav-items'

/**
 * One inset group of rows.
 *
 * Rounded and inset rather than full-bleed, which is the opposite of what
 * `ListSection` does — and deliberately. A holdings list wants density, so its
 * dividers run edge to edge and the rows read as one continuous surface. This
 * page is a menu of eleven destinations in four groups, and the thing the reader
 * needs is the boundary between groups: a card makes each one an object you can
 * skip over, where a run of identical hairlines makes all eleven one wall.
 */
function Group({ label, children }: { label?: string; children: React.ReactNode }) {
  return (
    <section>
      {/* The placeholder group has no heading it could honestly show: which
          groups there are is part of what the account read answers. */}
      {label && <h2 className="px-1 pb-2 text-xs font-medium text-muted-foreground">{label}</h2>}
      <div className="divide-y divide-border/60 overflow-hidden rounded-2xl border border-border/60 bg-card">
        {children}
      </div>
    </section>
  )
}

function Row({ to, label, icon: Icon }: NavItem) {
  return (
    <Link to={to} className="flex items-center gap-3 px-3 py-2.5 active:bg-accent">
      {/* A tile, not a loose glyph: eleven bare icons down a card have no common
          left edge (a calendar is wider than an eye), so the labels sat on a
          ragged margin. The tile also gives the row enough height to be a
          comfortable target without padding the text away from it. */}
      <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
        <Icon className="size-4" />
      </span>
      <span className="flex-1 truncate text-sm">{label}</span>
      <ChevronRight className="size-4 shrink-0 text-muted-foreground/60" />
    </Link>
  )
}

/**
 * The head of the page while the account is still being read.
 *
 * Placeholder rows rather than the seven links that are the same for both
 * roles, because the eighth through tenth are not: whether there is a 管理
 * group at all is the answer being waited on, and a menu that grows a card
 * after it is on screen is one the reader has already started reading.
 *
 * `role="status"` sits on the region and the boxes inside are decorative,
 * which is the convention `ui/skeleton` documents: labelling each box makes a
 * screen reader say 「加载中」 once per placeholder.
 */
function Pending() {
  return (
    <div role="status" aria-busy="true">
      <span className="sr-only">加载中</span>
      <div className="space-y-5">
        <div className="flex items-center gap-3">
          <Skeleton label="" className="size-12 shrink-0 rounded-2xl" />
          <div className="space-y-2">
            <Skeleton label="" className="h-4 w-24" />
            <Skeleton label="" className="h-3 w-14" />
          </div>
        </div>
        <Group>
          {Array.from({ length: 7 }).map((_, i) => (
            <div key={i} className="flex items-center gap-3 px-3 py-2.5">
              <Skeleton label="" className="size-8 shrink-0 rounded-lg" />
              <Skeleton label="" className="h-3.5 w-24" />
            </div>
          ))}
        </Group>
      </div>
    </div>
  )
}

/**
 * Everything the bottom bar has no room for.
 *
 * A route rather than a sheet: the back gesture then leaves it the way it leaves
 * any other page, and the bar can light "更多" up while you are in here. The groups
 * come from `moreGroups`, which subtracts what the bar already shows — so adding a
 * page to the nav makes it reachable on a phone without editing this file.
 *
 * The theme toggle lives here because the phone's header only has room for three
 * controls, and switching theme is not something you do mid-task.
 */
export function MorePage() {
  const { user } = useAuth()

  return (
    <div className="-mt-2 space-y-5 pb-2">
      {/* `user` is null until the account read lands, and every question this
          page asks of it answers the same as it does for a nameless normal
          user: `user?.name` is undefined, `user?.role === 'admin'` is false. So
          rendering through the null signs the page with a blank bold line,
          tells the reader they are a 普通用户 before anyone has said so, and
          lays the menu out as a non-admin — then splices the 管理 group in.
          Only a user in hand can be named; not having one is a placeholder. */}
      {user == null ? (
        <Pending />
      ) : (
        <>
          {/* Which account these links belong to is otherwise only behind an
              unlabelled glyph in the header, and this is the one tab that is about
              the account rather than about the money. */}
          <div className="flex items-center gap-3">
            <span className="flex size-12 shrink-0 items-center justify-center rounded-2xl bg-primary/12 text-primary">
              <User className="size-6" />
            </span>
            <div className="min-w-0">
              <div className="truncate text-base font-semibold text-foreground">{user.name}</div>
              <div className="text-xs text-muted-foreground">
                {user.role === 'admin' ? '管理员' : '普通用户'}
              </div>
            </div>
          </div>

          {moreGroups(user.role === 'admin').map((group) => (
            <Group key={group.label} label={group.label}>
              {group.items.map((item) => (
                <Row key={item.to} {...item} />
              ))}
            </Group>
          ))}
        </>
      )}

      <Group label="外观">
        <div className="flex items-center gap-3 px-3 py-2">
          <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
            <Palette className="size-4" />
          </span>
          <span className="flex-1 text-sm">主题</span>
          <ThemeToggle />
        </div>
      </Group>

      {/* Both were in the sidebar footer, which the phone no longer renders. */}
      <div className="flex flex-col gap-1 px-1 pt-1">
        <ModelBadge />
        <BuildInfo />
      </div>
    </div>
  )
}
