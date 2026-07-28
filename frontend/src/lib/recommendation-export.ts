import { toast } from 'sonner'
import type { RecommendationAction } from './recommendation-api'
import { formatMoney } from './format-number'

const LABEL = { buy: '买入', sell: '卖出' } as const

/**
 * The plan as a plain trade list to paste into a brokerage app: buys first,
 * then sells. Hold/watch entries are not trades and are left out.
 */
export function tradeListText(actions: RecommendationAction[]): string {
  const line = (a: RecommendationAction) =>
    `${LABEL[a.type as 'buy' | 'sell']} ${a.name?.trim() ? `${a.name}(${a.code})` : a.code} ${formatMoney(a.amount)}`
  return [
    ...actions.filter((a) => a.type === 'buy').map(line),
    ...actions.filter((a) => a.type === 'sell').map(line),
  ].join('\n')
}

export async function copyTradeList(actions: RecommendationAction[]) {
  try {
    await navigator.clipboard.writeText(tradeListText(actions))
    toast.success('已复制交易清单')
  } catch {
    toast.error('复制失败，请手动选择内容复制')
  }
}
