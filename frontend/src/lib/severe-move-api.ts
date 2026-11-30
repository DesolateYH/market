import { createClient } from './http'

// One board is ~30 upstream daily-bar reads on a cold cache.
const client = createClient(30_000)

export type SevereMoveRow = {
  code: string
  name: string
  change_pct: number
  date: string
  close: number
  /** 累计偏离值，十个交易日内各个起点里最大的那个。 */
  deviation_pct: number
  window_days: number
  /** 这一天收盘达到它就触发；跟着当天指数走。 */
  critical_price: number
  /** 现价离临界价还有几个点；零或负数就是已经触发。 */
  headroom_pct: number
  triggered: boolean
  /** 窗口里上一次触发的日期（按日线推出来的，不是读的公告）。 */
  reset_after?: string
  /** 下一个交易日、假设指数平盘时的临界价。 */
  next_critical_flat: number
  next_headroom_pct: number
}

export type SevereMoveBoard = {
  as_of: string
  index_name: string
  index_close: number
  index_change_pct: number
  rows: SevereMoveRow[]
  /** 日线没取到的票：没被算，不等于离触发线很远。 */
  failed: string[]
  /** 停牌的票。 */
  suspended: string[]
}

export async function getSevereMoveBoard(): Promise<SevereMoveBoard> {
  const { data } = await client.get<SevereMoveBoard>('/stocks/severe-move-board')
  return data
}
