import { Button } from '@/components/ui/button'
import type { HoldingPatch, HoldingsProposal } from '@/lib/assistant-api'
import type { HoldingInput } from '@/lib/portfolio-api'
import { NumField } from './fields'

type Props = {
  holdings: HoldingsProposal
  /** The book as it stands. undefined means it has not been read — not that it is empty. */
  current?: HoldingInput[]
  onChange: (next: HoldingsProposal) => void
}

export function HoldingsProposalFields({ holdings, current, onChange }: Props) {
  // Read from the book now rather than frozen into the proposal at turn time: this
  // card may have sat in the drawer for ten minutes, and the user may well have
  // edited the row in the form meanwhile. An em dash when the book could not be
  // read, never a 0 — a 0 here would read as "the row is empty".
  const before = (code: string): string => {
    if (!current) return '—'
    const row = current.find((holding) => holding.code === code)
    return row ? row.amount.toFixed(2) : '不在这个组合里'
  }

  const setPatch = (idx: number, patch: Partial<HoldingPatch>) =>
    onChange({
      ...holdings,
      patches: holdings.patches.map((row, rowIdx) => (rowIdx === idx ? { ...row, ...patch } : row)),
    })

  const dropPatch = (idx: number) =>
    onChange({ ...holdings, patches: holdings.patches.filter((_, rowIdx) => rowIdx !== idx) })

  return (
    <div className="space-y-2">
      {holdings.patches.map((patch, idx) => (
        <div key={patch.code} className="space-y-1 rounded-md border border-border p-2">
          <div className="flex items-center justify-between gap-2">
            <span className="text-sm font-medium">{patch.code}</span>
            <Button type="button" variant="ghost" size="sm" onClick={() => dropPatch(idx)}>
              不改这行
            </Button>
          </div>
          {/* An added row has no "before", and 「不在这个组合里」 would read as a
              complaint rather than the point of the row. */}
          <p className="text-xs text-muted-foreground">
            {patch.add ? `新增一行${patch.name ? `：${patch.name}` : ''}` : `现在 ${before(patch.code)}`}
          </p>
          {patch.remove ? (
            <p className="text-xs text-destructive">要删掉这一行</p>
          ) : (
            <div className="grid grid-cols-2 gap-2">
              <NumField
                label={patch.add ? `${patch.code} 金额` : `${patch.code} 改成`}
                value={patch.amount}
                placeholder={patch.add ? '必填' : '不改就留空'}
                onChange={(amount) => setPatch(idx, { amount })}
              />
              <NumField
                label={`${patch.code} 成本`}
                value={patch.cost_amount}
                placeholder={patch.add ? '没有就留空' : '不改就留空'}
                onChange={(cost_amount) => setPatch(idx, { cost_amount })}
              />
            </div>
          )}
        </div>
      ))}
      {holdings.patches.length === 0 && holdings.cash_amount === undefined && (
        <p className="text-xs text-destructive">一行都不剩了，这条提案没有内容可写</p>
      )}
      {holdings.cash_amount !== undefined && (
        <NumField
          label="现金改成"
          value={holdings.cash_amount}
          onChange={(cash_amount) => onChange({ ...holdings, cash_amount })}
        />
      )}
    </div>
  )
}
