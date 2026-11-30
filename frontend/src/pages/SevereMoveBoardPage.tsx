import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { getSevereMoveBoard, type SevereMoveRow } from '@/lib/severe-move-api'
import { Card, CardContent } from '@/components/ui/card'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ErrorState, PageHeader } from '@/components/states'
import { gainLossClass } from '@/lib/gain-loss'
import { useIsMobile } from '@/hooks/use-mobile'
import { ListSection } from '@/mobile/ListSection'

function signed(value: number): string {
  return `${value > 0 ? '+' : ''}${value.toFixed(2)}%`
}

/** 现价离临界价还有几个点；已经到线的写「已触发」，不写一个负的空间。 */
function headroomText(row: SevereMoveRow): string {
  return row.triggered ? '已触发' : signed(row.headroom_pct)
}

/**
 * 卡异动看板：深市主板十日涨幅靠前的股票，各自离「连续十个交易日累计偏离值 +100%」
 * （严重异常波动）还有多远。
 *
 * 临界价只说明当天最多能收到哪。收盘落在它哪一边，这张表算不了——2026-11 核对过的
 * 三次，差距都在 1 到 4 分钱。
 */
export function SevereMoveBoardPage() {
  const isMobile = useIsMobile()
  const { data, isLoading, isError, error, refetch } = useQuery({
    queryKey: ['severe-move-board'],
    queryFn: getSevereMoveBoard,
    // 临界价跟着指数走，盘中一分钟一变。
    refetchInterval: 60_000,
  })
  const rows = data?.rows ?? []

  return (
    <div className="space-y-4">
      <PageHeader
        title="卡异动看板"
        subtitle={
          data
            ? `${data.as_of} · ${data.index_name} ${data.index_close.toFixed(2)}（${signed(data.index_change_pct)}）`
            : '深市主板十日涨幅前 30'
        }
      />

      <p className="text-sm text-muted-foreground">
        临界价是当天收盘触发严重异常波动的那个价，按深交所《交易规则》5.4.3、5.4.4
        条和{data?.index_name ?? '深证A指'}算，跟着当天指数变。只对深市主板核对过；收盘落在临界价哪一边，这里算不了。
      </p>

      {data && data.failed.length > 0 && (
        <p className="text-sm text-muted-foreground" role="status">
          日线没取到、没有算的：{data.failed.join('、')}
        </p>
      )}
      {data && data.suspended.length > 0 && (
        <p className="text-sm text-muted-foreground">停牌：{data.suspended.join('、')}</p>
      )}

      <Card className={isMobile ? 'border-0 bg-transparent shadow-none' : undefined}>
        <CardContent className="p-0">
          {isError ? (
            <ErrorState
              hint="卡异动看板没算出来"
              error={error}
              onRetry={() => void refetch()}
              className={isMobile ? undefined : 'm-4'}
            />
          ) : isMobile ? (
            <>
              {rows.length > 0 && (
                <ListSection>
                  {rows.map((row) => (
                    <Link key={row.code} to={`/assets/${row.code}`} className="block px-4 py-3">
                      <div className="flex items-baseline gap-3">
                        <span className="min-w-0 flex-1 truncate text-sm font-medium">
                          {row.name}
                          <span className="ml-2 text-xs font-normal tabular-nums text-muted-foreground">{row.code}</span>
                        </span>
                        <span className="shrink-0 text-sm font-medium tabular-nums">{headroomText(row)}</span>
                      </div>
                      <p className="mt-0.5 text-xs tabular-nums text-muted-foreground">
                        现价 {row.close.toFixed(2)}
                        <span className={`ml-1 ${gainLossClass(row.change_pct)}`}>{signed(row.change_pct)}</span>
                        {' · '}临界价 {row.critical_price.toFixed(3)} · 累计偏离 {row.deviation_pct.toFixed(2)}%
                      </p>
                      <p className="mt-0.5 text-xs tabular-nums text-muted-foreground">
                        下一交易日指数平盘：{row.next_critical_flat.toFixed(3)}（{signed(row.next_headroom_pct)}）
                        {row.reset_after && ` · ${row.reset_after} 触发后重新起算`}
                      </p>
                    </Link>
                  ))}
                </ListSection>
              )}
              {isLoading && <p className="p-4 text-center text-sm text-muted-foreground">加载中…</p>}
              {!isLoading && rows.length === 0 && (
                <p className="p-4 text-center text-sm text-muted-foreground">暂无数据</p>
              )}
            </>
          ) : (
            <DataTable minWidth={860}>
              <TableHeader>
                <TableRow className="text-left text-muted-foreground">
                  <TableHead>股票</TableHead>
                  <TableHead className="text-right">现价</TableHead>
                  <TableHead className="text-right">今日</TableHead>
                  <TableHead className="text-right">累计偏离值</TableHead>
                  <TableHead className="text-right">临界价</TableHead>
                  <TableHead className="text-right">离临界价</TableHead>
                  <TableHead className="text-right">下一交易日（指数平盘）</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((row) => (
                  <TableRow key={row.code}>
                    <TableCell>
                      <Link className="font-medium underline-offset-2 hover:underline" to={`/assets/${row.code}`}>
                        {row.name}
                      </Link>
                      <span className="ml-2 text-xs tabular-nums text-muted-foreground">{row.code}</span>
                      {row.reset_after && (
                        <span className="ml-2 text-xs text-muted-foreground">{row.reset_after} 触发后重新起算</span>
                      )}
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{row.close.toFixed(2)}</TableCell>
                    <TableCell className={`text-right tabular-nums ${gainLossClass(row.change_pct)}`}>
                      {signed(row.change_pct)}
                    </TableCell>
                    <TableCell className="text-right tabular-nums">
                      {row.deviation_pct.toFixed(2)}%
                      <span className="ml-1 text-xs text-muted-foreground">{row.window_days} 日</span>
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{row.critical_price.toFixed(3)}</TableCell>
                    <TableCell className="text-right font-medium tabular-nums">{headroomText(row)}</TableCell>
                    <TableCell className="text-right tabular-nums">
                      {row.next_critical_flat.toFixed(3)}
                      <span className="ml-1 text-xs text-muted-foreground">{signed(row.next_headroom_pct)}</span>
                    </TableCell>
                  </TableRow>
                ))}
                {isLoading && (
                  <TableRow>
                    <TableCell colSpan={7} className="text-center text-muted-foreground">
                      加载中…
                    </TableCell>
                  </TableRow>
                )}
                {!isLoading && rows.length === 0 && (
                  <TableRow>
                    <TableCell colSpan={7} className="text-center text-muted-foreground">
                      暂无数据
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </DataTable>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
