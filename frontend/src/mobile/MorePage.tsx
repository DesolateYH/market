import { Link } from 'react-router-dom'
import { ChevronRight, Palette } from 'lucide-react'
import { useAuth } from '@/components/auth-context'
import { BuildInfo } from '@/components/BuildInfo'
import { ModelBadge } from '@/components/ModelBadge'
import { ThemeToggle } from '@/components/ThemeToggle'
import { moreGroups, type NavItem } from '@/lib/nav-items'

function Row({ to, label, icon: Icon }: NavItem) {
  return (
    <Link
      to={to}
      className="flex items-center gap-3 px-4 py-3.5 active:bg-accent"
    >
      <Icon className="size-4.5 shrink-0 text-muted-foreground" />
      <span className="flex-1 text-sm">{label}</span>
      <ChevronRight className="size-4 shrink-0 text-muted-foreground/60" />
    </Link>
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
  const groups = moreGroups(user?.role === 'admin')

  return (
    <div className="-mx-4 -mt-6 space-y-6 pb-2">
      {groups.map((group) => (
        <section key={group.label}>
          <h2 className="px-4 pb-1.5 pt-4 text-xs font-medium text-muted-foreground">
            {group.label}
          </h2>
          <div className="divide-y divide-border border-y border-border bg-card">
            {group.items.map((item) => (
              <Row key={item.to} {...item} />
            ))}
          </div>
        </section>
      ))}

      <section>
        <h2 className="px-4 pb-1.5 pt-4 text-xs font-medium text-muted-foreground">外观</h2>
        <div className="flex items-center gap-3 border-y border-border bg-card px-4 py-2.5">
          <Palette className="size-4.5 shrink-0 text-muted-foreground" />
          <span className="flex-1 text-sm">主题</span>
          <ThemeToggle />
        </div>
      </section>

      {/* Both were in the sidebar footer, which the phone no longer renders. */}
      <div className="flex flex-col gap-1 px-4 pt-2">
        <ModelBadge />
        <BuildInfo />
      </div>
    </div>
  )
}
