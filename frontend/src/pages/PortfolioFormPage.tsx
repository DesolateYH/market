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
import {
  createPortfolio,
  getPortfolio,
  updatePortfolio,
  type HoldingInput,
  type Portfolio,
} from '@/lib/portfolio-api'

type HoldingDraft = { code: string; amount: string }

function toHoldingDrafts(holdings: HoldingInput[]): HoldingDraft[] {
  return holdings.length
    ? holdings.map((h) => ({ code: h.code, amount: String(h.amount) }))
    : [{ code: '', amount: '' }]
}

interface FormProps {
  portfolioId: string | undefined
  isEdit: boolean
  initial: { name: string; description: string; holdings: HoldingDraft[] }
}

function PortfolioForm({ portfolioId, isEdit, initial }: FormProps) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  const [name, setName] = useState(initial.name)
  const [description, setDescription] = useState(initial.description)
  const [holdings, setHoldings] = useState<HoldingDraft[]>(initial.holdings)
  const [error, setError] = useState('')

  const mutation = useMutation({
    mutationFn: async () => {
      const parsed: HoldingInput[] = []
      for (const h of holdings) {
        const code = h.code.trim()
        const amount = Number(h.amount)
        if (!code) continue
        if (!Number.isFinite(amount) || amount <= 0) {
          throw new Error(`持仓 ${code} 的金额必须为正数`)
        }
        parsed.push({ code, amount })
      }
      if (!name.trim()) throw new Error('请填写组合名称')
      if (parsed.length === 0) throw new Error('至少添加一个持仓')
      const input = { name: name.trim(), description: description.trim(), holdings: parsed }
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
    onError: (err) => setError(err instanceof Error ? err.message : '保存失败'),
  })

  const updateHolding = (idx: number, patch: Partial<HoldingDraft>) =>
    setHoldings((hs) => hs.map((h, i) => (i === idx ? { ...h, ...patch } : h)))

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
            <Input id="name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="desc">描述</Label>
            <Input id="desc" value={description} onChange={(e) => setDescription(e.target.value)} />
          </div>

          <div className="space-y-2">
            <Label>持仓</Label>
            {holdings.map((h, idx) => (
              <div key={idx} className="flex gap-2">
                <Input
                  placeholder="代码 (如 AAPL / 000001)"
                  value={h.code}
                  onChange={(e) => updateHolding(idx, { code: e.target.value })}
                />
                <Input
                  placeholder="金额"
                  value={h.amount}
                  onChange={(e) => updateHolding(idx, { amount: e.target.value })}
                />
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  onClick={() => setHoldings((hs) => hs.filter((_, i) => i !== idx))}
                >
                  <Trash2 className="h-4 w-4" />
                </Button>
              </div>
            ))}
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setHoldings((hs) => [...hs, { code: '', amount: '' }])}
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
      initial={{ name: '', description: '', holdings: [{ code: '', amount: '' }] }}
    />
  )
}

// needed to satisfy TypeScript when Portfolio is imported but only used via getPortfolio return type
export type { Portfolio }
