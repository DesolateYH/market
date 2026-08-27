import type { ReactNode } from 'react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useIsMobile } from '@/hooks/use-mobile'
import { cn } from '@/lib/utils'

/**
 * A titled block: a `Card` on a desktop, a labelled section on a phone.
 *
 * Every section of every page in this app is a Card, and a Card's 24px each side
 * plus the shell's 16px leaves a 390px screen about 310px — narrower than most
 * of the tables the cards hold. Worse, a phone list is full-bleed by design
 * (`ListSection`'s `-mx-4` is measured against the shell's padding), so putting
 * one inside a card lands its dividers 8px short of the card's own edge.
 *
 * So on a phone the box goes away and the title becomes the section label, in
 * the same style the phone lists use for theirs.
 */
export function Section({ title, titleClassName, headerClassName, action, children, className }: {
  title: string
  /** Lands on the desktop CardTitle; the phone label has one size. */
  titleClassName?: string
  /**
   * Lands on the desktop CardHeader.
   *
   * It exists because this component replaced hand-written Cards that had tuned
   * their own headers — a `pb-2` here, a `flex-wrap` there so a long button
   * beside a long title drops to its own line on a narrow desktop. Dropping
   * those on the way through would have been a desktop change smuggled in by a
   * phone refactor.
   */
  headerClassName?: string
  /** Right of the title on both. A sort control, a link, a button. */
  action?: ReactNode
  children: ReactNode
  className?: string
}) {
  const isMobile = useIsMobile()

  if (isMobile) {
    return (
      <section className={cn('space-y-1.5', className)}>
        <div className="flex items-center justify-between gap-2">
          <h2 className="text-xs font-medium text-muted-foreground">{title}</h2>
          {action}
        </div>
        {children}
      </section>
    )
  }

  return (
    <Card className={className}>
      <CardHeader className={cn(action && 'flex-row items-center justify-between gap-2', headerClassName)}>
        <CardTitle className={titleClassName}>{title}</CardTitle>
        {action}
      </CardHeader>
      <CardContent>{children}</CardContent>
    </Card>
  )
}
