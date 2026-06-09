/** 红涨绿跌: positive → red (--up), negative → green (--down), zero → muted. */
export function gainLossClass(value: number): string {
  if (value > 0) return 'text-up'
  if (value < 0) return 'text-down'
  return 'text-muted-foreground'
}
