import { Loader2, Plus, Trash2 } from 'lucide-react'

import type { HoldingDraft } from '../types'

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
    <section className="rounded-lg border border-slate-200 bg-white p-5 shadow-sm">
      <div className="mb-4 flex items-center justify-between">
        <h2 className="text-lg font-semibold text-slate-950">我的持仓</h2>
        <button
          type="button"
          onClick={() => onChange([...holdings, { code: '', amount: '' }])}
          className="inline-flex items-center gap-1 rounded-md border border-slate-300 px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
        >
          <Plus size={16} />
          添加
        </button>
      </div>

      <div className="space-y-3">
        {holdings.map((holding, index) => (
          <div key={index} className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_40px] gap-2">
            <input
              type="text"
              placeholder="代码，如 005827 / AAPL"
              className="min-w-0 rounded-md border border-slate-300 px-3 py-2 text-sm uppercase outline-none focus:border-slate-900"
              value={holding.code}
              onChange={(event) => updateHolding(index, 'code', event.target.value)}
            />
            <input
              type="number"
              min="0"
              step="0.01"
              placeholder="金额"
              className="min-w-0 rounded-md border border-slate-300 px-3 py-2 text-sm outline-none focus:border-slate-900"
              value={holding.amount}
              onChange={(event) => updateHolding(index, 'amount', event.target.value)}
            />
            <button
              type="button"
              aria-label="删除持仓"
              onClick={() => removeHolding(index)}
              className="inline-flex h-10 w-10 items-center justify-center rounded-md text-red-600 hover:bg-red-50"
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
        className="mt-5 inline-flex w-full items-center justify-center gap-2 rounded-md bg-indigo-600 px-4 py-3 text-sm font-semibold text-white hover:bg-indigo-700 disabled:cursor-not-allowed disabled:opacity-60"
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

      {error ? <p className="mt-3 text-sm text-red-600">{error}</p> : null}
    </section>
  )
}
