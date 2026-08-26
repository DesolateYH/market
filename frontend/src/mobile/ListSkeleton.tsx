import { Skeleton } from '@/components/ui/skeleton'
import { ListSection } from './ListSection'

/**
 * The wait for a phone list, in the shape of the list.
 *
 * One grey slab that turns into eight rows moves everything under it the moment
 * the request lands, and on a phone "everything under it" is the rest of the
 * screen — so the page arrives by jumping. Placeholder rows in the real row's
 * proportions (name and identifier left, figure and change right, same padding,
 * same dividers) land where the rows land, and the content appears instead of
 * shoving.
 *
 * `role="status"` sits on the group and the boxes inside are decorative, which
 * is the convention `ui/skeleton` documents: labelling each box makes a screen
 * reader say 「加载中」 once per placeholder for a single list.
 */
export function ListSkeleton({ rows = 5, label = '加载中' }: { rows?: number; label?: string }) {
  return (
    <div role="status" aria-busy="true">
      <span className="sr-only">{label}</span>
      <ListSection>
        {Array.from({ length: rows }).map((_, i) => (
          <div key={i} className="flex items-center gap-3 px-4 py-3">
            <div className="min-w-0 flex-1 space-y-1.5">
              <Skeleton label="" className="h-3.5 w-32" />
              <Skeleton label="" className="h-3 w-20" />
            </div>
            <div className="shrink-0 space-y-1.5">
              <Skeleton label="" className="h-3.5 w-20" />
              <Skeleton label="" className="ml-auto h-3 w-12" />
            </div>
          </div>
        ))}
      </ListSection>
    </div>
  )
}
