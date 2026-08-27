import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { AlertTriangle, Info } from 'lucide-react'

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ErrorState, InlineEmpty } from '@/components/states'
import { fetchAccountIndustryMix, fetchIndustryMix, type IndustryMix } from '@/lib/look-through-api'
import { formatMoney } from '@/lib/format-number'
import { useIsMobile } from '@/hooks/use-mobile'
import { IndustryMixList } from '@/mobile/DashboardLists'

/** How many uncategorised lines to spell out before collapsing the tail. */
const TOP_UNCATEGORIZED = 5

const pct = (value: number) => `${value.toFixed(1)}%`

/**
 * "白酒 47%" invites exactly one follow-up — which holdings — and every code
 * already has a page. Rendered as a list rather than a joined string so each
 * code is its own link.
 */
function CodeLinks({ codes }: { codes: string[] }) {
  return (
    <>
      {codes.map((code, index) => (
        <span key={code}>
          {index > 0 ? '、' : null}
          <Link to={`/assets/${encodeURIComponent(code)}`} className="hover:underline">{code}</Link>
        </span>
      ))}
    </>
  )
}

/**
 * The bar is the whole point of the layout: an industry's share is only legible
 * against the same width every other row is measured on.
 */
function WeightBar({ weightPct }: { weightPct: number }) {
  return (
    <div className="h-1.5 w-full rounded-full bg-muted" aria-hidden>
      <div
        className="h-1.5 rounded-full bg-primary"
        style={{ width: `${Math.min(100, Math.max(0, weightPct))}%` }}
      />
    </div>
  )
}

function MixTable({ mix }: { mix: IndustryMix }) {
  const isMobile = useIsMobile()
  const uncategorizedTotal = mix.uncategorized.reduce((sum, item) => sum + item.amount, 0)
  // Rows on a phone: four columns at minWidth={480} put 金额 and 主要来自 off a
  // 390px screen, and the weight bar — the thing that makes a share legible —
  // was squeezed into a third of the row's width.
  if (isMobile) return <IndustryMixList mix={mix} />
  return (
    <DataTable minWidth={480}>
      <TableHeader>
        <TableRow className="text-left text-muted-foreground">
          <TableHead className="font-medium">行业</TableHead>
          <TableHead className="text-right font-medium">占组合</TableHead>
          <TableHead className="text-right font-medium">金额</TableHead>
          <TableHead className="font-medium">主要来自</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {mix.slices.map((slice) => (
          <TableRow key={slice.industry}>
            <TableCell className="font-medium">
              {slice.industry}
              <WeightBar weightPct={slice.weight_pct} />
            </TableCell>
            <TableCell className="text-right tabular-nums align-top">{pct(slice.weight_pct)}</TableCell>
            <TableCell className="text-right tabular-nums align-top text-muted-foreground">{formatMoney(slice.amount)}</TableCell>
            <TableCell className="align-top text-xs text-muted-foreground"><CodeLinks codes={slice.via_codes} /></TableCell>
          </TableRow>
        ))}
        {/* Same table, same denominator: money with no industry is a row here
            rather than a footnote, because for most books it is the biggest row. */}
        {uncategorizedTotal > 0 ? (
          <TableRow className="text-muted-foreground">
            <TableCell className="font-medium">无法归类</TableCell>
            <TableCell className="text-right tabular-nums align-top">
              {mix.total_amount > 0 ? pct((uncategorizedTotal / mix.total_amount) * 100) : '—'}
            </TableCell>
            <TableCell className="text-right tabular-nums align-top">{formatMoney(uncategorizedTotal)}</TableCell>
            <TableCell className="align-top text-xs">见下方原因</TableCell>
          </TableRow>
        ) : null}
      </TableBody>
    </DataTable>
  )
}

/**
 * A portfolio's industry exposure, funds included.
 *
 * It is fetched separately from the look-through it is built on: the
 * classification adds an upstream round trip per distinct code, and holding the
 * whole 穿透 tab open for it would make the part that already worked feel broken.
 */
export function IndustryMixCard({ portfolioId }: { portfolioId?: string }) {
  const query = useQuery({
    // No portfolio id means the whole account, which is a different question and
    // so a different cache entry.
    queryKey: ['industry-mix', portfolioId ?? 'account'],
    queryFn: () => (portfolioId ? fetchIndustryMix(portfolioId) : fetchAccountIndustryMix()),
    // Industry boards do not move, and the server caches classifications for a
    // week; refetching on focus buys nothing.
    staleTime: 30 * 60 * 1000,
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>{portfolioId ? '行业分布' : '行业分布（全部组合）'}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-3">
        {query.isLoading ? (
          <Skeleton className="h-40 w-full" label="正在归类行业" />
        ) : query.isError ? (
          <ErrorState hint="未能取到行业归类结果" error={query.error} onRetry={() => query.refetch()} />
        ) : query.data && (query.data.slices.length > 0 || query.data.uncategorized.length > 0) ? (
          <>
            {/* Above the table: a concentration nobody chose is the reason to
                compute a mix rather than just list one. */}
            {query.data.findings?.length ? (
              <ul className="space-y-2">
                {query.data.findings.map((finding) => (
                  <li key={`${finding.rule}-${finding.title}`} className="flex gap-2">
                    {finding.severity === 'warning' ? (
                      <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-(--down)" aria-hidden />
                    ) : (
                      <Info className="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground" aria-hidden />
                    )}
                    <div>
                      <p className="text-sm font-medium">{finding.title}</p>
                      <p className="text-xs text-muted-foreground">{finding.detail}</p>
                    </div>
                  </li>
                ))}
              </ul>
            ) : null}
            <MixTable mix={query.data} />
            {query.data.uncategorized.length > 0 ? (
              <div className="rounded-md border border-border bg-muted/40 p-3">
                <p className="text-sm font-medium">无法归类的部分</p>
                <ul className="mt-1 space-y-1 text-xs text-muted-foreground">
                  {query.data.uncategorized.slice(0, TOP_UNCATEGORIZED).map((item, index) => (
                    <li key={`${item.code ?? 'x'}-${index}`}>
                      {item.code ? (
                        <Link to={`/assets/${encodeURIComponent(item.code)}`} className="hover:underline">
                          {item.name || item.code}
                        </Link>
                      ) : (
                        item.name || '未知'
                      )}
                      （{formatMoney(item.amount)}）：{item.reason}
                    </li>
                  ))}
                </ul>
                {query.data.uncategorized.length > TOP_UNCATEGORIZED ? (
                  <p className="mt-1 text-xs text-muted-foreground">
                    另有 {query.data.uncategorized.length - TOP_UNCATEGORIZED} 项金额更小的未列出。
                  </p>
                ) : null}
              </div>
            ) : null}
            {query.data.caveats.length > 0 ? (
              <ul className="space-y-1 text-xs text-muted-foreground">
                {query.data.caveats.map((caveat) => (
                  <li key={caveat}>{caveat}</li>
                ))}
              </ul>
            ) : null}
          </>
        ) : (
          <InlineEmpty
            hint={portfolioId
              ? '还没有可以归类的持仓：这个组合没有持仓金额，或者持有的都不是 A 股标的。'
              : '还没有可以归类的持仓：账号里没有持仓金额，或者持有的都不是 A 股标的。'}
          />
        )}
      </CardContent>
    </Card>
  )
}
