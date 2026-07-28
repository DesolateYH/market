import { useEffect, useMemo, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Delta } from '@/components/Delta'
import { equalWeights, rebalance } from '@/lib/rebalance'

type Holding = { code: string; name?: string; amount: number }

/** Target weights matching the book as it stands today (the no-op plan). */
function currentWeights(holdings: Holding[]): Record<string, string> {
  const total = holdings.reduce((sum, h) => sum + h.amount, 0)
  const weights: Record<string, string> = {}
  for (const h of holdings) {
    weights[h.code] = total > 0 ? String(Number(((h.amount * 100) / total).toFixed(2))) : '0'
  }
  return weights
}

function toDraft(weights: Record<string, number>): Record<string, string> {
  return Object.fromEntries(Object.entries(weights).map(([code, w]) => [code, String(w)]))
}

/**
 * Deterministic counterpart to the AI 调仓建议 tab: pick target weights and see
 * exactly how much of each holding to buy or sell. Nothing is persisted — it is
 * a scratchpad the user reads before placing trades.
 */
// Target weights are a plan, not a measurement: retyping them on every visit
// is what stops anyone from actually rebalancing against a target. They stay
// client-side (the panel is a calculator, not a stored portfolio setting), so
// localStorage per portfolio is the right home.
const targetsKey = (portfolioId: string) => `rebalance-targets:${portfolioId}`

function storedTargets(portfolioId?: string): Record<string, string> | null {
  if (!portfolioId) return null
  try {
    const raw = window.localStorage.getItem(targetsKey(portfolioId))
    if (!raw) return null
    const parsed = JSON.parse(raw) as unknown
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return null
    const out: Record<string, string> = {}
    for (const [code, value] of Object.entries(parsed as Record<string, unknown>)) {
      if (typeof value === 'string') out[code] = value
    }
    return Object.keys(out).length ? out : null
  } catch {
    return null // unreadable storage is not worth breaking the panel over
  }
}

export function RebalancePanel({ holdings, cash, portfolioId }: { holdings: Holding[]; cash?: number; portfolioId?: string }) {
  const [open, setOpen] = useState(false)
  const [targets, setTargets] = useState<Record<string, string>>(
    () => storedTargets(portfolioId) ?? currentWeights(holdings),
  )

  useEffect(() => {
    if (!portfolioId) return
    try {
      window.localStorage.setItem(targetsKey(portfolioId), JSON.stringify(targets))
    } catch {
      // Private mode / quota: the calculator still works, it just forgets.
    }
  }, [portfolioId, targets])
  const [withCash, setWithCash] = useState(false)

  const invested = holdings.reduce((sum, h) => sum + h.amount, 0)
  const investable = withCash && cash ? invested + cash : invested
  const numeric = useMemo(() => {
    const out: Record<string, number> = {}
    for (const [code, raw] of Object.entries(targets)) out[code] = Number(raw)
    return out
  }, [targets])
  const { rows, totalTargetWeight } = rebalance(holdings, numeric, investable)
  const balanced = Math.abs(totalTargetWeight - 100) < 0.05

  // A single holding is always 100% — there is nothing to rebalance against.
  if (holdings.length < 2) return null

  return (
    <Card>
      <CardContent className="p-4">
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          className="flex w-full items-center justify-between text-left text-base font-semibold hover:text-primary"
        >
          再平衡测算
          <span className="text-xs font-normal text-muted-foreground">{open ? '收起' : '展开'}</span>
        </button>
        {open ? (
          <div className="mt-3 space-y-3">
            <div className="flex flex-wrap items-center gap-2">
              <Button size="sm" variant="outline" onClick={() => setTargets(toDraft(equalWeights(holdings.map((h) => h.code))))}>等权</Button>
              <Button size="sm" variant="outline" onClick={() => setTargets(currentWeights(holdings))}>重置</Button>
              {cash ? (
                <label className="flex items-center gap-1.5 text-sm text-muted-foreground">
                  <input
                    type="checkbox"
                    checked={withCash}
                    onChange={(e) => setWithCash(e.target.checked)}
                    aria-label={`纳入现金 ¥${cash.toLocaleString('en-US')}`}
                  />
                  纳入现金 ¥{cash.toLocaleString('en-US')}
                </label>
              ) : null}
            </div>
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="text-left text-muted-foreground">
                    <th className="py-1">代码</th>
                    <th className="py-1 text-right tabular-nums">当前</th>
                    <th className="py-1 text-right">目标 %</th>
                    <th className="py-1 text-right tabular-nums">目标金额</th>
                    <th className="py-1 text-right tabular-nums">调整</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => (
                    <tr key={row.code} className="border-t border-border">
                      <td className="py-1.5 font-medium">{row.code}</td>
                      <td className="py-1.5 text-right tabular-nums">{Math.round(row.current).toLocaleString('en-US')}</td>
                      <td className="py-1.5 text-right">
                        <input
                          type="number"
                          step="0.01"
                          min="0"
                          value={targets[row.code] ?? ''}
                          aria-label={`${row.code} 目标权重 %`}
                          onChange={(e) => setTargets((t) => ({ ...t, [row.code]: e.target.value }))}
                          className="w-20 rounded-md border border-border bg-background px-2 py-1 text-sm"
                        />
                      </td>
                      <td className="py-1.5 text-right tabular-nums">{Math.round(row.targetAmount).toLocaleString('en-US')}</td>
                      <td className="py-1.5 text-right tabular-nums"><Delta value={row.delta} digits={0} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <p className={balanced ? 'text-sm text-muted-foreground' : 'text-sm text-destructive'}>
              {`合计 ${totalTargetWeight.toFixed(1)}%${balanced ? '' : '（需为 100%）'} · 可配置金额 ¥${Math.round(investable).toLocaleString('en-US')}`}
            </p>
          </div>
        ) : null}
      </CardContent>
    </Card>
  )
}
