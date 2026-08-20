import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import type { TradeProposal } from '@/lib/assistant-api'
import { NumField } from './fields'

const SIDE_LABEL: Record<TradeProposal['side'], string> = {
  buy: '买入',
  sell: '卖出',
  dividend: '分红',
}

const SIDES = Object.keys(SIDE_LABEL) as TradeProposal['side'][]

export function TradeProposalFields({
  trade,
  onChange,
}: {
  trade: TradeProposal
  onChange: (next: TradeProposal) => void
}) {
  const set = (patch: Partial<TradeProposal>) => onChange({ ...trade, ...patch })
  return (
    <div className="grid grid-cols-2 gap-2">
      <label className="block text-xs text-muted-foreground">
        代码
        <Input
          aria-label="代码"
          className="mt-1"
          value={trade.code}
          onChange={(event) => set({ code: event.target.value.trim().toUpperCase() })}
        />
      </label>
      <label className="block text-xs text-muted-foreground">
        方向
        <Select
          aria-label="方向"
          className="mt-1"
          size="sm"
          value={trade.side}
          onChange={(event) => set({ side: event.target.value as TradeProposal['side'] })}
        >
          {SIDES.map((side) => <option key={side} value={side}>{SIDE_LABEL[side]}</option>)}
        </Select>
      </label>
      <label className="block text-xs text-muted-foreground">
        日期
        <Input
          aria-label="日期"
          className="mt-1"
          placeholder="YYYY-MM-DD"
          value={trade.trade_date}
          onChange={(event) => set({ trade_date: event.target.value.trim() })}
        />
      </label>
      <NumField label="金额" value={trade.amount} onChange={(amount) => set({ amount: amount ?? 0 })} />
      {/* 留空不是 0：账本把「没记份额」当未知处理，填 0 会变成真的 0 份。 */}
      <NumField label="份额" value={trade.shares} placeholder="没记就留空" onChange={(shares) => set({ shares })} />
      <NumField label="费用" value={trade.fee} placeholder="没有就留空" onChange={(fee) => set({ fee })} />
      <label className="col-span-2 block text-xs text-muted-foreground">
        名称
        <Input
          aria-label="名称"
          className="mt-1"
          placeholder="选填"
          value={trade.name ?? ''}
          onChange={(event) => set({ name: event.target.value })}
        />
      </label>
      <label className="col-span-2 block text-xs text-muted-foreground">
        备注
        <Input
          aria-label="备注"
          className="mt-1"
          placeholder="选填"
          value={trade.note ?? ''}
          onChange={(event) => set({ note: event.target.value })}
        />
      </label>
    </div>
  )
}
