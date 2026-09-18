import { useState } from 'react'
import { Download } from 'lucide-react'
import { Link, useSearchParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Select } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { EmptyState, ErrorState, PageHeader } from '@/components/states'
import { useIsMobile } from '@/hooks/use-mobile'
import { AlertEventList } from '@/mobile/AlertEventList'
import { ListSkeleton } from '@/mobile/ListSkeleton'
import { ALERT_EXPORT_CAP, alertEventsExportUrl, listAlertEvents, listAlerts, type AlertEvent } from '@/lib/alert-api'
import { listPortfolios } from '@/lib/portfolio-api'
import { formatDateTime } from '@/lib/format-date'
import { formatMetricValue } from '@/lib/format-number'
import { openDownload } from '@/lib/auth-token'

const severityLabels: Record<string, string> = { info: '信息', warning: '警告', critical: '严重' }

// Lists grow without bound; fetch one page at a time and let the user ask for
// the next, rather than silently cutting the history off at the first 50.
const PAGE = 50


export function AlertEventsPage() {
  const isMobile = useIsMobile()
  const [severity, setSeverity] = useState('all')
  // The portfolio filter lives in the URL so other pages can link straight to
  // "the events of this portfolio" instead of dumping the user on the full list.
  const [searchParams, setSearchParams] = useSearchParams()
  const portfolioId = searchParams.get('portfolio') ?? ''
  // The rule filter lives in the URL for the same reason as the portfolio one: a
  // rule card links straight to "what this rule has reported".
  const ruleId = searchParams.get('rule') ?? ''
  const setPortfolioId = (id: string) => setSearchParams(id ? { portfolio: id } : {}, { replace: true })
  const clearRuleId = () => {
    const next = new URLSearchParams(searchParams)
    next.delete('rule')
    setSearchParams(next, { replace: true })
  }
  const [limit, setLimit] = useState(PAGE)
  const { data, isLoading, isError, error, refetch } = useQuery({
    queryKey: ['alert-events', portfolioId, severity, limit, ruleId],
    queryFn: () =>
      listAlertEvents(portfolioId || undefined, limit, severity === 'all' ? undefined : severity, ruleId || undefined),
    // Keep the rows on screen while a bigger slice loads, but not when the
    // filters change — then the old rows would be answering the old question.
    placeholderData: (prev, prevQuery) => {
      const key = prevQuery?.queryKey as unknown[] | undefined
      return key && key[1] === portfolioId && key[2] === severity && key[4] === ruleId ? prev : undefined
    },

  })
  // A short page means the server had nothing more to give.
  const hasMore = (data?.length ?? 0) >= limit
  // Events since migration 025 carry the name they fired under; the rule list is
  // only needed to name the older rows.
  const rules = useQuery({ queryKey: ['alerts', 'all'], queryFn: () => listAlerts() })
  const portfolios = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })
  const ruleName = (ev: AlertEvent) =>
    // What it fired under wins over what the rule is called now: this row is a
    // record of something that happened, and a rename does not change it.
    ev.rule_name || rules.data?.find((r) => r.id === ev.rule_id)?.name
  const portfolioName = (id: string) => portfolios.data?.find((p) => p.id === id)?.name
  const filtered = data ?? []
  const unfiltered = severity === 'all' && !portfolioId && !ruleId
  // Named from the events themselves so a deleted rule still labels its own filter.
  const filteredRuleName =
    ruleId ? (data?.find((ev) => ev.rule_id === ruleId)?.rule_name ?? rules.data?.find((r) => r.id === ruleId)?.name) : undefined

  // Shared between the two presentations below, so the phone can never end up
  // filtering by a different set of things than the desktop.
  const filters = (
    <>
      <Select
        size="sm"
        className="w-auto max-md:w-full max-md:flex-1"
        value={portfolioId}
        onChange={(e) => setPortfolioId(e.target.value)}
        aria-label="组合筛选"
      >
        <option value="">全部组合</option>
        {portfolios.data?.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
      </Select>
      <Select
        size="sm"
        className="w-auto max-md:w-full max-md:flex-1"
        value={severity}
        onChange={(e) => setSeverity(e.target.value)}
        aria-label="严重级别筛选"
      >
        <option value="all">全部级别</option>
        {Object.entries(severityLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
      </Select>
    </>
  )

  const loadMore = hasMore && (
    <div className="mt-3 flex justify-center">
      <Button variant="outline" size="sm" onClick={() => setLimit((l) => l + PAGE)}>
        加载更多
      </Button>
    </div>
  )

  // The page shows one slice at a time; the file is the whole history behind the
  // same filters, with the rule and 组合 names spelled out instead of the ids the
  // rows actually store.
  const exportBlock = (
    <div className="mt-4 flex flex-wrap items-center gap-2 border-t pt-3">
      <Button
        variant="outline"
        size="sm"
        onClick={() => void openDownload(alertEventsExportUrl(
          portfolioId || undefined,
          severity === 'all' ? undefined : severity,
          ruleId || undefined,
        ))}
      >
        <Download className="h-4 w-4" /> 导出 CSV
      </Button>
      <span className="text-xs text-muted-foreground">
        按当前筛选导出，最多 {ALERT_EXPORT_CAP.toLocaleString('zh-CN')} 条。
        文件里写的是规则名和组合名——已删除的规则仍保留事件，那一列留空。
      </span>
    </div>
  )

  return (
    <div className="space-y-5">
      <PageHeader title="告警事件" />
      {/* A filter the user cannot see is a filter they will misread the page
          through. The portfolio one is a visible select; this one arrives by link. */}
      {ruleId && (
        <div className="flex flex-wrap items-center gap-2 rounded-md border bg-muted/40 px-3 py-2 text-sm">
          <span className="text-muted-foreground">
            {filteredRuleName ? `只看规则 「${filteredRuleName}」 的触发记录` : '只看这条规则的触发记录'}
          </span>
          <button type="button" onClick={clearRuleId} className="text-primary underline underline-offset-4">
            看全部
          </button>
        </div>
      )}
      {isLoading && (isMobile ? <ListSkeleton rows={4} label="正在加载触发记录" /> : <Skeleton className="h-32 w-full" />)}
      {isError && <ErrorState error={error} onRetry={() => refetch()} />}
      {data && data.length === 0 && unfiltered && <EmptyState title="还没有触发记录。" />}
      {/* Three lines per event on a phone, not seven columns behind a sideways
          swipe. See mobile/AlertEventList for why the message gets its own line
          instead of being a truncated ListRow title. */}
      {data && (data.length > 0 || !unfiltered) && isMobile && (
        <div className="space-y-3">
          <div className="flex items-center gap-2">{filters}</div>
          <AlertEventList
            events={filtered}
            portfolioNameOf={portfolioName}
            ruleNameOf={ruleName}
            ruleExists={(id) => !!rules.data?.some((r) => r.id === id)}
            footer={<>{loadMore}{exportBlock}</>}
          />
        </div>
      )}
      {data && (data.length > 0 || !unfiltered) && !isMobile && (
        <Card>
          <CardHeader className="flex-row items-center justify-between gap-2">
            <CardTitle>最近触发</CardTitle>
            <div className="flex items-center gap-2">{filters}</div>
          </CardHeader>
          <CardContent>
            {filtered.length === 0 && <p className="py-2 text-sm text-muted-foreground">没有匹配的记录。</p>}
            <DataTable minWidth={760}>
              <TableHeader>
                <TableRow className="text-left text-muted-foreground">
                  <TableHead className="font-normal">时间</TableHead>
                  <TableHead className="font-normal">级别</TableHead>
                  <TableHead className="font-normal">组合</TableHead>
                  <TableHead className="font-normal">规则</TableHead>
                  <TableHead className="font-normal">消息</TableHead>
                  <TableHead className="font-normal">观测值</TableHead>
                  <TableHead className="font-normal">阈值</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {filtered.map((ev) => (
                  <TableRow key={ev.id}>
                    <TableCell className="whitespace-nowrap">{formatDateTime(ev.fired_at)}</TableCell>
                    <TableCell>{severityLabels[ev.severity] ?? ev.severity}</TableCell>
                    {/* A row on its own says nothing about which portfolio it
                        concerns; deleted targets stay plain text, not dead links. */}
                    <TableCell className="whitespace-nowrap">
                      {portfolioName(ev.portfolio_id) ? (
                        <Link to={`/portfolios/${ev.portfolio_id}?tab=overview`} className="hover:underline">
                          {portfolioName(ev.portfolio_id)}
                        </Link>
                      ) : '—'}
                    </TableCell>
                    {/* A deleted rule keeps its events, so the name can outlive
                        the link target: name it, but do not offer a dead link. */}
                    <TableCell>
                      {!ruleName(ev) ? (
                        '—'
                      ) : rules.data?.some((r) => r.id === ev.rule_id) ? (
                        <Link to={`/alerts/${ev.rule_id}/edit`} className="hover:underline">
                          {ruleName(ev)}
                        </Link>
                      ) : (
                        <span title="这条规则已删除，事件记录保留">{ruleName(ev)}</span>
                      )}
                    </TableCell>
                    <TableCell className="text-muted-foreground">{ev.message}</TableCell>
                    <TableCell className="tabular-nums">{formatMetricValue(ev.observed_value)}</TableCell>
                    <TableCell className="tabular-nums text-muted-foreground">
                      {formatMetricValue(ev.threshold)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </DataTable>
            {loadMore}
            {exportBlock}
          </CardContent>
        </Card>
      )}
    </div>
  )
}
