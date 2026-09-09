import { Briefcase, MoreHorizontal, StickyNote, X } from 'lucide-react'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'

/**
 * The three per-code actions, behind one control.
 *
 * On a desktop 编辑备注 / 加入组合 / 移除 are three icon buttons at the end of the
 * row. Each is 36px, so on a 390px screen — inside a Card, so about 310px of row
 * — they take a third of the width before the fund has been named, and the name
 * and the quote are what the list is for.
 *
 * They also read as three unlabelled glyphs, one of which removes the code. A
 * menu spells all three out, which is worth more on a phone than the one extra
 * tap costs: none of these is an action anyone performs in a run.
 */
export function WatchlistRowActions({ code, onEditNote, onAddToPortfolio, onRemove, addDisabled }: {
  code: string
  onEditNote: () => void
  onAddToPortfolio: () => void
  onRemove: () => void
  addDisabled: boolean
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          aria-label={`${code} 的操作`}
          className="mt-0.5 inline-flex size-11 shrink-0 items-center justify-center rounded-md text-muted-foreground active:bg-accent"
        >
          <MoreHorizontal className="size-4" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-40">
        <DropdownMenuItem onSelect={onEditNote}>
          <StickyNote className="size-4" /> 编辑备注
        </DropdownMenuItem>
        <DropdownMenuItem disabled={addDisabled} onSelect={onAddToPortfolio}>
          <Briefcase className="size-4" /> 加入组合
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={onRemove}>
          <X className="size-4" /> 从名单移除
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
