import { useEffect, useState } from 'react'
import { Loader2, Plus, Trash2 } from 'lucide-react'

import { Input } from '@/components/ui/input'
import { resolveSecurityName } from '@/lib/security-name-api'
import type { HoldingDraft } from '../types'
import { FormError } from '@/components/ui/form-error'

type HoldingsEditorProps = {
  holdings: HoldingDraft[]
  error: string
  isAnalyzing: boolean
  onChange: (holdings: HoldingDraft[]) => void
  onAnalyze: () => void
}

export function HoldingsEditor({ holdings, error, isAnalyzing, onChange, onAnalyze }: HoldingsEditorProps) {
  const updateHolding = (index: number, field: keyof HoldingDraft, value: string) => {
    onChange(holdings.map((holding, currentIndex) => (currentIndex === index ? { ...holding, [field]: value } : holding)))
  }

  const removeHolding = (index: number) => {
    const nextHoldings = holdings.filter((_, currentIndex) => currentIndex !== index)
    onChange(nextHoldings.length > 0 ? nextHoldings : [{ code: '', amount: '' }])
  }

  return (
    <section className="rounded-lg border border-border bg-card p-5 shadow-xs">
      <div className="mb-4 flex items-center justify-between">
        <h2 className="text-lg font-semibold text-foreground">我的持仓</h2>
        <button
          type="button"
          onClick={() => onChange([...holdings, { code: '', amount: '' }])}
          className="inline-flex items-center gap-1 rounded-md border border-input px-3 py-2 text-sm font-medium text-foreground/80 hover:bg-accent max-md:h-11 max-md:px-4"
        >
          <Plus size={16} />
          添加
        </button>
      </div>

      <div className="space-y-3">
        {holdings.map((holding, index) => (
          // Two fields side by side leave 131px each inside a card on a 390px
          // screen, and the code's placeholder is 「代码，如 005827 / AAPL」 — the
          // one piece of help a first-time user gets, cut off after four
          // characters. On a phone the code takes the row and the amount goes
          // under it; the bin sits beside both.
          <div
            key={index}
            className="grid items-start gap-2 max-md:grid-cols-[minmax(0,1fr)_2.75rem] md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_40px]"
          >
            <div className="min-w-0 max-md:col-start-1 max-md:row-start-1">
              <Input
                type="text"
                aria-label="资产代码"
                placeholder="代码，如 005827 / AAPL"
                // A ticker is not prose: iOS autocapitalises, autocorrects and
                // spell-checks this field by default, and 「005827」 typed next to
                // a remembered word comes back as something else.
                autoCapitalize="characters"
                autoCorrect="off"
                spellCheck={false}
                className="min-w-0 uppercase"
                value={holding.code}
                onChange={(event) => updateHolding(index, 'code', event.target.value)}
              />
              <HoldingNameHint code={holding.code} />
            </div>
            <Input
              type="number"
              aria-label="持仓金额"
              min="0"
              step="0.01"
              // type=number alone gives Android a numeric pad and iOS a full
              // keyboard with a number row; decimal is the one with a decimal key.
              inputMode="decimal"
              placeholder="金额"
              className="min-w-0 max-md:col-start-1 max-md:row-start-2"
              value={holding.amount}
              onChange={(event) => updateHolding(index, 'amount', event.target.value)}
            />
            <button
              type="button"
              aria-label="删除持仓"
              onClick={() => removeHolding(index)}
              className="inline-flex h-10 w-10 items-center justify-center rounded-md text-destructive hover:bg-destructive/10 max-md:col-start-2 max-md:row-span-2 max-md:row-start-1 max-md:size-11 max-md:self-center"
            >
              <Trash2 size={16} />
            </button>
          </div>
        ))}
      </div>

      <button
        type="button"
        onClick={onAnalyze}
        disabled={isAnalyzing}
        className="mt-5 inline-flex w-full items-center justify-center gap-2 rounded-md bg-primary px-4 py-3 text-sm font-semibold text-primary-foreground hover:bg-primary/90 disabled:cursor-not-allowed disabled:opacity-60"
      >
        {isAnalyzing ? (
          <>
            <Loader2 className="animate-spin" size={18} />
            分析中...
          </>
        ) : (
          '开始智能分析'
        )}
      </button>

      <FormError error={error} className="mt-3" />
    </section>
  )
}

// 代码输入防抖 500ms 后回显解析出的中文名。结果连同其 code 一起保存，
// 渲染时只在 code 仍一致时显示，天然丢弃过期响应，无需在 effect 里重置状态。
function HoldingNameHint({ code }: { code: string }) {
  const [resolved, setResolved] = useState<{ code: string; name: string } | null>(null)

  useEffect(() => {
    const trimmed = code.trim()
    if (!trimmed) return
    let cancelled = false
    const timer = setTimeout(() => {
      resolveSecurityName(trimmed.toUpperCase())
        .then((name) => {
          if (!cancelled) setResolved({ code, name })
        })
        .catch(() => {})
    }, 500)
    return () => {
      cancelled = true
      clearTimeout(timer)
    }
  }, [code])

  if (!resolved || resolved.code !== code) return null
  return resolved.name ? (
    <p className="mt-1 truncate text-xs text-muted-foreground">{resolved.name}</p>
  ) : (
    <p className="mt-1 text-xs text-muted-foreground">未识别</p>
  )
}
