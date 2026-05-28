import type { HoldingDraft, HoldingInput } from '../types'

type ParseHoldingDraftsResult = {
  holdings: HoldingInput[]
  error?: string
}

export function parseHoldingDrafts(drafts: HoldingDraft[]): ParseHoldingDraftsResult {
  const holdings: HoldingInput[] = []

  for (const draft of drafts) {
    const code = draft.code.trim().toUpperCase()
    const rawAmount = draft.amount.trim()

    if (!code && !rawAmount) {
      continue
    }
    if (!code) {
      return { holdings: [], error: '请输入资产代码' }
    }

    const amount = Number(rawAmount)
    if (!Number.isFinite(amount) || amount <= 0) {
      return { holdings: [], error: '请输入大于 0 的持仓金额' }
    }

    holdings.push({ code, amount })
  }

  if (holdings.length === 0) {
    return { holdings: [], error: '请输入至少一个有效的持仓' }
  }

  return { holdings }
}
