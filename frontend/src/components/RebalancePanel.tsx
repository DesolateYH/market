import { useEffect, useMemo, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { CheckboxField } from '@/components/ui/checkbox'
import { Delta } from '@/components/Delta'
import { alignTargets, currentWeights, equalWeights, rebalance } from '@/lib/rebalance'
import { formatAmount, formatMoney } from '@/lib/format-number'
import { useIsMobile } from '@/hooks/use-mobile'
import { RebalanceList } from '@/mobile/PortfolioPanelLists'

type Holding = { code: string; name?: string; amount: number }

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
  const isMobile = useIsMobile()
  const [open, setOpen] = useState(false)
  const [plan, setPlan] = useState<Record<string, string>>(() => storedTargets(portfolioId) ?? {})

  useEffect(() => {
    if (!portfolioId) return
    try {
      window.localStorage.setItem(targetsKey(portfolioId), JSON.stringify(plan))
    } catch {
      // Private mode / quota: the calculator still works, it just forgets.
    }
  }, [portfolioId, plan])
  const [withCash, setWithCash] = useState(false)

  // Derived rather than stored, so buying or selling a holding re-aligns the
  // plan on the spot instead of leaving a stale one from an earlier session.
  const { targets, unset } = useMemo(() => alignTargets(holdings, plan), [holdings, plan])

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
              <Button size="sm" variant="outline" onClick={() => setPlan(toDraft(equalWeights(holdings.map((h) => h.code))))}>等权</Button>
              <Button size="sm" variant="outline" onClick={() => setPlan(currentWeights(holdings))}>重置</Button>
              {cash ? (
                <CheckboxField
                  className="gap-1.5 text-muted-foreground"
                  checked={withCash}
                  onChange={(e) => setWithCash(e.target.checked)}
                  aria-label={`纳入现金 ${formatMoney(cash)}`}
                  label={`纳入现金 ${formatMoney(cash)}`}
                />
              ) : null}
            </div>
            {/* Rows on a phone: five columns at minWidth={480} put 目标金额 and
                调整 — the two the calculator exists to produce — off a 390px
                screen. */}
            {isMobile ? (
              <RebalanceList
                rows={rows}
                targets={targets}
                unset={unset}
                onTarget={(code, value) => setPlan({ ...targets, [code]: value })}
              />
            ) : (
            <DataTable minWidth={480}>
              <TableHeader>
                <TableRow className="text-left text-muted-foreground">
                  <TableHead>代码</TableHead>
                  <TableHead className="text-right tabular-nums">当前</TableHead>
                  <TableHead className="text-right">目标 %</TableHead>
                  <TableHead className="text-right tabular-nums">目标金额</TableHead>
                  <TableHead className="text-right tabular-nums">调整</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((row) => (
                  <TableRow key={row.code}>
                    <TableCell className="font-medium">
                      {row.code}
                      {unset.includes(row.code) ? (
                        <span className="ml-1 text-xs font-normal text-amber-600 dark:text-amber-400">新持仓尚未设定目标</span>
                      ) : null}
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{formatAmount(row.current)}</TableCell>
                    <TableCell className="text-right">
                      <input
                        type="number"
                        step="0.01"
                        min="0"
                        value={targets[row.code] ?? ''}
                        aria-label={`${row.code} 目标权重 %`}
                        // Save the whole aligned map, so one edit also adopts the
                        // seeded rows and forgets codes that are no longer held.
                        onChange={(e) => setPlan({ ...targets, [row.code]: e.target.value })}
                        inputMode="decimal"
                        className="w-20 rounded-md border border-border bg-background px-2 py-1 text-sm max-md:text-base"
                      />
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{formatAmount(row.targetAmount)}</TableCell>
                    <TableCell className="text-right tabular-nums"><Delta value={row.delta} digits={0} /></TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </DataTable>
            )}
            <p className={balanced ? 'text-sm text-muted-foreground' : 'text-sm text-destructive'}>
              {`合计 ${totalTargetWeight.toFixed(1)}%${balanced ? '' : '（需为 100%）'} · 可配置金额 ${formatMoney(investable)}`}
            </p>
          </div>
        ) : null}
      </CardContent>
    </Card>
  )
}
