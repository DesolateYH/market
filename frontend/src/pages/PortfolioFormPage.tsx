import { useCallback, useEffect, useRef, useState } from 'react'
import { useBlocker, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent } from '@/components/ui/card'
import { Select } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { FormActions } from '@/components/ui/form-actions'
import { ErrorState, PageHeader } from '@/components/states'
import { PortfolioScreenshotImport } from '@/components/PortfolioScreenshotImport'
import { parseHoldingsCSV } from '@/lib/csv-holdings'
import { getApiErrorMessage } from '@/lib/api'
import { FormError } from '@/components/ui/form-error'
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

const rowIsBlank = (h: HoldingDraft): boolean => Object.values(h).every((v) => v.trim() === '')

// The six holding fields, in render order. Named once so the column header and
// the per-row labels cannot drift apart.
const HOLDING_COLUMNS = ['代码', '中文名', '金额', '成本', '昨日收益', '持有收益'] as const

// Widths shared by the header row and every holding row, so they line up.
const HOLDING_GRID = 'sm:grid-cols-[1.1fr_1.1fr_1fr_1fr_1fr_1fr_auto]'

// A placeholder is the only thing naming these columns, and it disappears the
// moment a value is typed. On a narrow screen the row also stacks, so the label
// has to travel with the field rather than sit in a header.
function FieldLabel({ children }: { children: React.ReactNode }) {
  return <span className="mb-1 block text-xs text-muted-foreground sm:hidden">{children}</span>
}

function toHoldingDrafts(holdings: HoldingInput[]): HoldingDraft[] {
  return holdings.length
    ? holdings.map((h) => ({
        code: h.code,
        name: h.name ?? '',
        amount: String(h.amount),
        // == null, not truthiness: 0 is a real record — a position exactly at
        // break-even, or a day that closed flat. Blanking it here made the
        // submit drop the field (optNum('') is undefined), and the PUT replaces
        // the whole book, so 「+0」 in the detail page became 「—」 after a save
        // that only meant to rename the portfolio.
        cost_amount: h.cost_amount == null ? '' : String(h.cost_amount),
        yesterday_gain: h.yesterday_gain == null ? '' : String(h.yesterday_gain),
        holding_gain: h.holding_gain == null ? '' : String(h.holding_gain),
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
  const [params, setParams] = useSearchParams()
  // The assistant's import card links here with ?import=<id>.
  const adoptImportId = params.get('import') ?? ''
  useEffect(() => {
    if (!adoptImportId) return
    // Consumed once. Left in the URL it would re-adopt the import over a form the
    // user has since edited, on every reload.
    const next = new URLSearchParams(params)
    next.delete('import')
    setParams(next, { replace: true })
  }, [adoptImportId, params, setParams])

  const navigate = useNavigate()
  const queryClient = useQueryClient()

  const [name, setName] = useState(initial.name)
  const [description, setDescription] = useState(initial.description)
  const [cashAmount, setCashAmount] = useState(initial.cash_amount)
  const [riskProfile, setRiskProfile] = useState<Portfolio['risk_profile']>(initial.risk_profile)
  const [holdings, setHoldings] = useState<HoldingDraft[]>(initial.holdings)
  const [error, setError] = useState('')

  // Typing a 30-holding book is ~120 boxes copied off a brokerage app, and a
  // stray sidebar click or a trackpad swipe-back threw all of it away without
  // a word. Compare against the snapshot the form opened with rather than a
  // "touched" flag, so undoing an edit stops counting as unsaved.
  const [snapshot] = useState(() => JSON.stringify(initial))
  const dirty =
    JSON.stringify({ name, description, cash_amount: cashAmount, risk_profile: riskProfile, holdings }) !== snapshot

  // useBlocker gets a function, not the boolean: react-router evaluates it at
  // navigation time, and the post-save redirect happens in the same tick that
  // clears the flag — a value captured at render would still say "unsaved".
  const dirtyRef = useRef(false)
  useEffect(() => {
    dirtyRef.current = dirty
  }, [dirty])
  const blocker = useBlocker(useCallback(() => dirtyRef.current, []))

  useEffect(() => {
    if (!dirty) return
    const warn = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])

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
      for (const [idx, h] of holdings.entries()) {
        const code = h.code.trim()
        const amount = Number(h.amount)
        if (!code) {
          // A row left entirely blank is the form's own starting state and what
          // 「添加持仓」 leaves behind, so it is not a mistake. A row carrying
          // any data is: dropping it silently made 持仓合计 above disagree with
          // what actually got saved, and nothing on screen said which.
          if (rowIsBlank(h)) continue
          throw new Error(`第 ${idx + 1} 行填了内容但没有代码，请补上代码或删除该行`)
        }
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
      // Nothing is unsaved any more, so the redirect below must not be
      // challenged by the guard.
      dirtyRef.current = false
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
    // Append merges into the drafts that are already on screen: cost and gains
    // are hand-typed and no import can bring them back, so a matching row only
    // has its amount topped up and everything else is left as the user left it.
    setHoldings((current) => {
      const next = current.map((h) => ({ ...h }))
      const byCode = new Map<string, HoldingDraft>()
      for (const draft of next) {
        const code = draft.code.trim().toUpperCase()
        if (code && !byCode.has(code)) byCode.set(code, draft)
      }
      for (const h of imported) {
        const existing = byCode.get(h.code.trim().toUpperCase())
        if (existing) {
          existing.amount = String(Number((num(existing.amount) + h.amount).toFixed(2)))
          continue
        }
        const draft = toHoldingDrafts([h])[0]
        byCode.set(h.code.trim().toUpperCase(), draft)
        next.push(draft)
      }
      return next
    })
  }

  return (
    <Card className="max-w-2xl">
      {/* No CardHeader: the page's own <PageHeader> already carries this title,
          so the card repeated it verbatim. pt-6 replaces the padding the header
          used to contribute. */}
      <CardContent className="pt-6">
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
              <Select
                id="risk"
                value={riskProfile}
                onChange={(e) => setRiskProfile(e.target.value as Portfolio['risk_profile'])}
              >
                <option value="conservative">保守</option>
                <option value="balanced">平衡</option>
                <option value="aggressive">进取</option>
              </Select>
            </div>
          </div>

          <PortfolioScreenshotImport
            mode={isEdit ? 'edit' : 'create'}
            portfolioId={portfolioId}
            adoptImportId={adoptImportId}
            onApply={applyImportedHoldings}
          />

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
            {/* Only meaningful once the row is laid out in columns; below sm
                each field carries its own label instead. */}
            <div
              data-testid="holding-columns"
              className={`hidden gap-2 px-1 text-xs text-muted-foreground sm:grid ${HOLDING_GRID}`}
            >
              {HOLDING_COLUMNS.map((c) => <span key={c}>{c}</span>)}
              <span className="w-10" />
            </div>
            {holdings.map((h, idx) => (
              <div
                key={idx}
                className={`grid grid-cols-1 gap-2 rounded-md border border-border p-2 sm:border-0 sm:p-0 ${HOLDING_GRID}`}
              >
                <div>
                  <FieldLabel>代码</FieldLabel>
                  <Input
                    placeholder="代码"
                    maxLength={MAX_CODE}
                    value={h.code}
                    onChange={(e) => updateHolding(idx, { code: e.target.value, name: '' })}
                  />
                </div>
                <div>
                  <FieldLabel>中文名</FieldLabel>
                  <Input
                    placeholder="中文名"
                    maxLength={MAX_NAME}
                    value={h.name}
                    onChange={(e) => updateHolding(idx, { name: e.target.value })}
                  />
                </div>
                <div>
                  <FieldLabel>金额</FieldLabel>
                  <Input
                    placeholder="金额"
                    value={h.amount}
                    onChange={(e) => updateHolding(idx, { amount: e.target.value })}
                  />
                </div>
                <div>
                  <FieldLabel>成本</FieldLabel>
                  <Input
                    placeholder="成本"
                    value={h.cost_amount}
                    onChange={(e) => updateHolding(idx, { cost_amount: e.target.value })}
                  />
                  {impliedCost(h) != null && (
                    <button
                      type="button"
                      className="mt-1 text-xs text-primary hover:underline"
                      onClick={() => updateHolding(idx, { cost_amount: String(impliedCost(h)) })}
                    >
                      成本 {impliedCost(h)!.toLocaleString('en-US')}?
                    </button>
                  )}
                </div>
                <div>
                  <FieldLabel>昨日收益</FieldLabel>
                  <Input
                    placeholder="昨日收益"
                    value={h.yesterday_gain}
                    onChange={(e) => updateHolding(idx, { yesterday_gain: e.target.value })}
                  />
                </div>
                <div>
                  <FieldLabel>持有收益</FieldLabel>
                  <Input
                    placeholder="持有收益"
                    value={h.holding_gain}
                    onChange={(e) => updateHolding(idx, { holding_gain: e.target.value })}
                  />
                </div>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="justify-self-end sm:self-start"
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

          <FormError error={error} />

          {blocker.state === 'blocked' && (
            <div role="alertdialog" aria-label="未保存的修改" className="rounded-md border border-primary/40 bg-primary/5 p-3">
              <p className="text-sm text-foreground">这个组合尚未保存，离开会丢掉刚才填的内容。</p>
              <div className="mt-3 flex gap-2">
                <Button type="button" size="sm" onClick={() => blocker.reset?.()}>留在此页</Button>
                <Button type="button" size="sm" variant="outline" onClick={() => blocker.proceed?.()}>放弃修改离开</Button>
              </div>
            </div>
          )}

          <FormActions>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '保存中…' : '保存'}
            </Button>
            <Button type="button" variant="outline" onClick={() => navigate(-1)}>
              取消
            </Button>
          </FormActions>
        </form>
      </CardContent>
    </Card>
  )
}

function EditForm({ id }: { id: string }) {
  const { data: existing, isLoading, error, refetch } = useQuery({
    queryKey: ['portfolio', id],
    queryFn: () => getPortfolio(id),
  })

  if (isLoading) return <Skeleton className="h-32 w-full" />
  if (!existing) return <ErrorState error={error} onRetry={() => refetch()} />

  return (
    <div className="space-y-5">
      <PageHeader title="编辑组合" />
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
    </div>
  )
}

export function PortfolioFormPage() {
  const { id } = useParams()

  if (id) {
    return <EditForm id={id} />
  }

  return (
    <div className="space-y-5">
      <PageHeader title="新建组合" />
      <PortfolioForm
        portfolioId={undefined}
        isEdit={false}
        initial={{ name: '', description: '', cash_amount: '0', risk_profile: 'balanced', holdings: [emptyHoldingDraft()] }}
      />
    </div>
  )
}

// needed to satisfy TypeScript when Portfolio is imported but only used via getPortfolio return type
export type { Portfolio }
