import { useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { ErrorState } from '@/components/states'
import { PortfolioScreenshotImport } from '@/components/PortfolioScreenshotImport'
import { parseHoldingsCSV } from '@/lib/csv-holdings'
import { getApiErrorMessage } from '@/lib/api'
// Mirrors the server's limits (domain.MaxNameRunes / MaxDescriptionRunes /
// MaxCodeRunes) so a long paste is stopped at the keyboard rather than after
// a round trip.
const MAX_NAME = 100
const MAX_DESCRIPTION = 1000
const MAX_CODE = 32
import {
  createPortfolio,
  getPortfolio,
  updatePortfolio,
  type HoldingInput,
  type Portfolio,
} from '@/lib/portfolio-api'

type HoldingDraft = {
  code: string
  name: string
  amount: string
  cost_amount: string
  yesterday_gain: string
  holding_gain: string
}

const emptyHoldingDraft = (): HoldingDraft => ({
  code: '',
  name: '',
  amount: '',
  cost_amount: '',
  yesterday_gain: '',
  holding_gain: '',
})

function toHoldingDrafts(holdings: HoldingInput[]): HoldingDraft[] {
  return holdings.length
    ? holdings.map((h) => ({
        code: h.code,
        name: h.name ?? '',
        amount: String(h.amount),
        cost_amount: h.cost_amount ? String(h.cost_amount) : '',
        yesterday_gain: h.yesterday_gain ? String(h.yesterday_gain) : '',
        holding_gain: h.holding_gain ? String(h.holding_gain) : '',
      }))
    : [emptyHoldingDraft()]
}

interface FormProps {
  portfolioId: string | undefined
  isEdit: boolean
  initial: {
    name: string
    description: string
    cash_amount: string
    risk_profile: Portfolio['risk_profile']
    holdings: HoldingDraft[]
  }
}

export function PortfolioForm({ portfolioId, isEdit, initial }: FormProps) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  const [name, setName] = useState(initial.name)
  const [description, setDescription] = useState(initial.description)
  const [cashAmount, setCashAmount] = useState(initial.cash_amount)
  const [riskProfile, setRiskProfile] = useState<Portfolio['risk_profile']>(initial.risk_profile)
  const [holdings, setHoldings] = useState<HoldingDraft[]>(initial.holdings)
  const [error, setError] = useState('')

  const mutation = useMutation({
    mutationFn: async () => {
      const cash = Number(cashAmount || '0')
      if (!Number.isFinite(cash) || cash < 0) throw new Error('可用现金必须为非负数')
      // Optional numeric field: empty -> omitted; non-numeric -> validation
      // error (rather than silently dropped); gains may be negative, cost may not.
      const optNum = (raw: string, label: string, code: string, allowNeg: boolean): number | undefined => {
        const s = raw.trim()
        if (s === '') return undefined
        const n = Number(s)
        if (!Number.isFinite(n)) throw new Error(`持仓 ${code} 的${label}必须为数字`)
        if (!allowNeg && n < 0) throw new Error(`持仓 ${code} 的${label}不能为负`)
        return n
      }
      const parsed: HoldingInput[] = []
      const seen = new Set<string>()
      for (const h of holdings) {
        const code = h.code.trim()
        const amount = Number(h.amount)
        if (!code) continue
        if (!Number.isFinite(amount) || amount <= 0) {
          throw new Error(`持仓 ${code} 的金额必须为正数`)
        }
        // The backend rejects duplicates too, but in English and only after a
        // round trip; say it here, in the same words as the rest of the form.
        if (seen.has(code.toUpperCase())) {
          throw new Error(`持仓 ${code} 重复，请合并为一行`)
        }
        seen.add(code.toUpperCase())
        parsed.push({
          code,
          name: h.name.trim() || undefined,
          amount,
          cost_amount: optNum(h.cost_amount, '成本', code, false),
          yesterday_gain: optNum(h.yesterday_gain, '昨日收益', code, true),
          holding_gain: optNum(h.holding_gain, '持有收益', code, true),
        })
      }
      if (!name.trim()) throw new Error('请填写组合名称')
      if (parsed.length === 0) throw new Error('至少添加一个持仓')
      const input = {
        name: name.trim(),
        description: description.trim(),
        cash_amount: cash,
        risk_profile: riskProfile,
        holdings: parsed,
      }
      if (isEdit) {
        await updatePortfolio(portfolioId!, input)
        return portfolioId!
      }
      const res = await createPortfolio(input)
      return res.id
    },
    onSuccess: (savedId) => {
      queryClient.invalidateQueries({ queryKey: ['portfolios'] })
      queryClient.invalidateQueries({ queryKey: ['portfolio', savedId] })
      navigate(`/portfolios/${savedId}`)
    },
    onError: (err) => setError(getApiErrorMessage(err)),
  })

  // Live totals of what is currently typed in, so the numbers can be checked
  // against the brokerage app before saving. Unparsable rows count as 0.
  const num = (raw: string) => (Number.isFinite(Number(raw)) ? Number(raw) : 0)
  const draftTotal = holdings.reduce((sum, h) => sum + num(h.amount), 0)
  const draftCash = num(cashAmount)

  // Brokerage apps show 金额 and 持有收益, not cost — so offer the subtraction
  // rather than making it by hand. Only when cost is still empty: never
  // overwrite a number the user typed.
  const impliedCost = (h: HoldingDraft): number | null => {
    if (h.cost_amount.trim() !== '') return null
    const amount = Number(h.amount)
    const gain = Number(h.holding_gain)
    if (h.amount.trim() === '' || h.holding_gain.trim() === '') return null
    if (!Number.isFinite(amount) || !Number.isFinite(gain)) return null
    const cost = amount - gain
    return cost > 0 ? Number(cost.toFixed(2)) : null
  }

  const updateHolding = (idx: number, patch: Partial<HoldingDraft>) =>
    setHoldings((hs) => hs.map((h, i) => (i === idx ? { ...h, ...patch } : h)))

  // Pairs with the CSV export: edit the sheet in Excel, bring it back.
  const onCSVSelected = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    e.target.value = '' // let the same file be picked again after a fix
    if (!file) return
    const { holdings: imported, error: parseError } = parseHoldingsCSV(await file.text())
    if (parseError) {
      setError(parseError)
      return
    }
    setError('')
    applyImportedHoldings(imported, 'replace')
  }

  const applyImportedHoldings = (imported: HoldingInput[], mode: 'append' | 'replace') => {
    if (mode === 'replace') {
      setHoldings(toHoldingDrafts(imported))
      return
    }
    setHoldings((current) => {
      const merged = new Map<string, number>()
      for (const h of current) {
        const code = h.code.trim().toUpperCase()
        const amount = Number(h.amount)
        if (code && Number.isFinite(amount) && amount > 0) {
          merged.set(code, (merged.get(code) ?? 0) + amount)
        }
      }
      for (const h of imported) {
        const code = h.code.trim().toUpperCase()
        merged.set(code, (merged.get(code) ?? 0) + h.amount)
      }
      return Array.from(merged.entries()).map(([code, amount]) => ({
        code,
        name: '',
        amount: String(Number(amount.toFixed(2))),
        cost_amount: '',
        yesterday_gain: '',
        holding_gain: '',
      }))
    })
  }

  return (
    <Card className="max-w-2xl">
      <CardHeader>
        <CardTitle>{isEdit ? '编辑组合' : '新建组合'}</CardTitle>
      </CardHeader>
      <CardContent>
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault()
            setError('')
            mutation.mutate()
          }}
        >
          <div className="space-y-2">
            <Label htmlFor="name">名称</Label>
            <Input id="name" maxLength={MAX_NAME} value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="desc">描述</Label>
            <Input id="desc" maxLength={MAX_DESCRIPTION} value={description} onChange={(e) => setDescription(e.target.value)} />
          </div>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="cash">可用现金</Label>
              <Input id="cash" value={cashAmount} onChange={(e) => setCashAmount(e.target.value)} />
            </div>
            <div className="space-y-2">
              <Label htmlFor="risk">风险档位</Label>
              <select
                id="risk"
                className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                value={riskProfile}
                onChange={(e) => setRiskProfile(e.target.value as Portfolio['risk_profile'])}
              >
                <option value="conservative">保守</option>
                <option value="balanced">平衡</option>
                <option value="aggressive">进取</option>
              </select>
            </div>
          </div>

          <PortfolioScreenshotImport mode={isEdit ? 'edit' : 'create'} onApply={applyImportedHoldings} />

          <div className="space-y-1">
            <Label htmlFor="csv-import">导入 CSV</Label>
            <input
              id="csv-import"
              type="file"
              accept=".csv,text/csv"
              className="block w-full text-sm text-muted-foreground file:mr-3 file:rounded-md file:border file:border-input file:bg-background file:px-3 file:py-1.5 file:text-sm"
              onChange={onCSVSelected}
            />
            <p className="text-xs text-muted-foreground">
              支持本应用导出的 CSV（code,name,amount,cost_amount…），也支持只有 code 和 amount 两列的表格；导入会替换下方持仓。
            </p>
          </div>

          <div className="space-y-2">
            <Label>持仓</Label>
            {holdings.map((h, idx) => (
              <div key={idx} className="grid grid-cols-1 gap-2 sm:grid-cols-[1.1fr_1.1fr_1fr_1fr_1fr_1fr_auto]">
                <Input
                  placeholder="代码"
                  maxLength={MAX_CODE}
                  value={h.code}
                  onChange={(e) => updateHolding(idx, { code: e.target.value, name: '' })}
                />
                <Input
                  placeholder="中文名"
                  maxLength={MAX_NAME}
                  value={h.name}
                  onChange={(e) => updateHolding(idx, { name: e.target.value })}
                />
                <Input
                  placeholder="金额"
                  value={h.amount}
                  onChange={(e) => updateHolding(idx, { amount: e.target.value })}
                />
                <div className="space-y-1">
                  <Input
                    placeholder="成本"
                    value={h.cost_amount}
                    onChange={(e) => updateHolding(idx, { cost_amount: e.target.value })}
                  />
                  {impliedCost(h) != null && (
                    <button
                      type="button"
                      className="text-xs text-primary hover:underline"
                      onClick={() => updateHolding(idx, { cost_amount: String(impliedCost(h)) })}
                    >
                      成本 {impliedCost(h)!.toLocaleString('en-US')}?
                    </button>
                  )}
                </div>
                <Input
                  placeholder="昨日收益"
                  value={h.yesterday_gain}
                  onChange={(e) => updateHolding(idx, { yesterday_gain: e.target.value })}
                />
                <Input
                  placeholder="持有收益"
                  value={h.holding_gain}
                  onChange={(e) => updateHolding(idx, { holding_gain: e.target.value })}
                />
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label={`删除第 ${idx + 1} 行持仓`}
                  onClick={() => setHoldings((hs) => hs.filter((_, i) => i !== idx))}
                >
                  <Trash2 className="h-4 w-4" />
                </Button>
              </div>
            ))}
            <p className="text-xs text-muted-foreground">
              {`持仓合计 ¥${draftTotal.toLocaleString('en-US')} · 含现金 ¥${(draftTotal + draftCash).toLocaleString('en-US')}`}
            </p>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setHoldings((hs) => [...hs, emptyHoldingDraft()])}
            >
              <Plus className="h-4 w-4" /> 添加持仓
            </Button>
          </div>

          {error && <p className="text-sm text-destructive">{error}</p>}

          <div className="flex gap-3">
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '保存中…' : '保存'}
            </Button>
            <Button type="button" variant="outline" onClick={() => navigate(-1)}>
              取消
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  )
}

function EditForm({ id }: { id: string }) {
  const { data: existing, isLoading, refetch } = useQuery({
    queryKey: ['portfolio', id],
    queryFn: () => getPortfolio(id),
  })

  if (isLoading) return <Skeleton className="h-32 w-full" />
  if (!existing) return <ErrorState onRetry={() => refetch()} />

  return (
    <PortfolioForm
      key={id}
      portfolioId={id}
      isEdit
      initial={{
        name: existing.name,
        description: existing.description,
        cash_amount: String(existing.cash_amount ?? 0),
        risk_profile: existing.risk_profile ?? 'balanced',
        holdings: toHoldingDrafts(existing.holdings),
      }}
    />
  )
}

export function PortfolioFormPage() {
  const { id } = useParams()

  if (id) {
    return <EditForm id={id} />
  }

  return (
    <PortfolioForm
      portfolioId={undefined}
      isEdit={false}
      initial={{ name: '', description: '', cash_amount: '0', risk_profile: 'balanced', holdings: [emptyHoldingDraft()] }}
    />
  )
}

// needed to satisfy TypeScript when Portfolio is imported but only used via getPortfolio return type
export type { Portfolio }
