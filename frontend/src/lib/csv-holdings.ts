import type { HoldingInput } from './portfolio-api'

type ParseResult = { holdings: HoldingInput[]; error?: string }

/** Minimal RFC 4180 row splitter: handles quoted fields and doubled quotes. */
function splitRow(line: string): string[] {
  const cells: string[] = []
  let cell = ''
  let quoted = false
  for (let i = 0; i < line.length; i++) {
    const ch = line[i]
    if (quoted) {
      if (ch === '"') {
        if (line[i + 1] === '"') {
          cell += '"'
          i++
        } else {
          quoted = false
        }
      } else {
        cell += ch
      }
    } else if (ch === '"') {
      quoted = true
    } else if (ch === ',') {
      cells.push(cell)
      cell = ''
    } else {
      cell += ch
    }
  }
  cells.push(cell)
  return cells.map((c) => c.trim())
}

// The exporter prefixes a cell starting with = + - @ with an apostrophe so
// spreadsheets don't run it as a formula; undo that on the way back in.
const unguard = (cell: string) => (cell.startsWith("'") ? cell.slice(1) : cell)

const optionalNumber = (raw: string | undefined): number | undefined => {
  const s = (raw ?? '').trim()
  if (s === '') return undefined
  const n = Number(s)
  return Number.isFinite(n) ? n : undefined
}

/**
 * Parse a holdings sheet — the app's own CSV export, or any sheet with a code
 * column and an amount column. Returns a single error message (with the row
 * number) rather than importing a partially-understood file.
 */
export function parseHoldingsCSV(text: string): ParseResult {
  const lines = text.replace(/^\uFEFF/, '').split(/\r?\n/).filter((l) => l.trim() !== '')
  if (lines.length === 0) return { holdings: [], error: 'CSV 是空的' }

  const header = splitRow(lines[0]).map((h) => h.toLowerCase())
  const col = (name: string) => header.indexOf(name)
  const codeAt = col('code')
  const amountAt = col('amount')
  if (codeAt < 0) return { holdings: [], error: 'CSV 缺少 code 列' }
  if (amountAt < 0) return { holdings: [], error: 'CSV 缺少 amount 列' }
  const nameAt = col('name')
  const costAt = col('cost_amount')
  const gainAt = col('holding_gain')

  const holdings: HoldingInput[] = []
  // The form refuses duplicates on save; catching them here points at the rows
  // instead of failing later with no line numbers.
  const seenAt = new Map<string, number>()
  for (let i = 1; i < lines.length; i++) {
    const cells = splitRow(lines[i])
    const code = unguard(cells[codeAt] ?? '')
    if (code === '') return { holdings: [], error: `第 ${i + 1} 行缺少代码` }
    const key = code.toUpperCase()
    const firstRow = seenAt.get(key)
    if (firstRow !== undefined) {
      return { holdings: [], error: `代码 ${code} 重复（第 ${firstRow} 行和第 ${i + 1} 行），请合并为一行` }
    }
    seenAt.set(key, i + 1)
    const amount = Number(cells[amountAt])
    if (!Number.isFinite(amount) || amount <= 0) {
      return { holdings: [], error: `第 ${i + 1} 行的金额必须为正数` }
    }
    const holding: HoldingInput = { code, amount }
    const name = nameAt >= 0 ? unguard(cells[nameAt] ?? '') : ''
    if (name) holding.name = name
    const cost = optionalNumber(costAt >= 0 ? cells[costAt] : undefined)
    if (cost !== undefined) holding.cost_amount = cost
    const gain = optionalNumber(gainAt >= 0 ? cells[gainAt] : undefined)
    if (gain !== undefined) holding.holding_gain = gain
    holdings.push(holding)
  }
  if (holdings.length === 0) return { holdings: [], error: 'CSV 里没有可导入的持仓' }
  return { holdings }
}
