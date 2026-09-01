import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import {
  listAccounts,
  createAccount,
  updateAccount,
  deleteAccount,
  getAccountAIConfig,
  updateAccountAIConfig,
  testAccountAIConfig,
} from '@/lib/accounts-api'
import type { AIConfigUpdate } from '@/lib/settings-api'
import { getApiErrorMessage } from '@/lib/api'
import { AIConfigForm } from '@/components/AIConfigForm'
import { Button } from '@/components/ui/button'
import { useConfirm, usePrompt } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select } from '@/components/ui/select'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Sheet, SheetContent } from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'
import { ErrorState, PageHeader } from '@/components/states'
import { useIsMobile } from '@/hooks/use-mobile'
import { AccountList } from '@/mobile/AdminLists'
import { ListSkeleton } from '@/mobile/ListSkeleton'
import { FormError } from '@/components/ui/form-error'

export function AccountsPage() {
  const isMobile = useIsMobile()
  const queryClient = useQueryClient()
  const { confirm, confirmDialog } = useConfirm()
  const { prompt, promptDialog } = usePrompt()
  const {
    data: accounts,
    isLoading: accountsLoading,
    isError: accountsFailed,
    error: accountsError,
    refetch: refetchAccounts,
  } = useQuery({ queryKey: ['accounts'], queryFn: listAccounts })

  const [name, setName] = useState('')
  const [role, setRole] = useState('user')
  const [passphrase, setPassphrase] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [aiUserId, setAiUserId] = useState<string | null>(null)

  const create = useMutation({
    mutationFn: () => createAccount({ name, role, passphrase }),
    onSuccess: () => {
      setName('')
      setPassphrase('')
      setRole('user')
      setError(null)
      toast.success('账号已创建')
      queryClient.invalidateQueries({ queryKey: ['accounts'] })
    },
    onError: (err) => setError(getApiErrorMessage(err)),
  })

  const reset = useMutation({
    mutationFn: ({ id, next }: { id: string; next: string }) =>
      updateAccount(id, { passphrase: next }),
    onSuccess: () => toast.success('口令已重置'),
    onError: (err) => setError(getApiErrorMessage(err)),
  })

  const del = useMutation({
    mutationFn: (id: string) => deleteAccount(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['accounts'] }),
    onError: (err) => setError(getApiErrorMessage(err)),
  })

  async function handleDelete(id: string) {
    const ok = await confirm({
      title: '删除该账号？',
      description: '名下的组合、流水、告警和报表都会一并删除，无法撤销。',
      confirmLabel: '删除账号',
      destructive: true,
    })
    if (ok) del.mutate(id)
  }

  async function handleResetPassphrase(id: string) {
    // type=password rather than the native prompt's clear text: an admin resets
    // these with someone standing next to them more often than not.
    const next = await prompt({
      title: '重置该账号的口令',
      label: '新口令',
      type: 'password',
      confirmLabel: '重置',
      validate: (value) => (value.length < 6 ? '口令至少 6 位' : ''),
    })
    if (next == null) return
    setError(null)
    reset.mutate({ id, next })
  }

  return (
    <div className="flex flex-col gap-6">
      {confirmDialog}
      {promptDialog}
      <PageHeader title="账号管理" />
      <FormError error={error} />

      <Card>
        <CardHeader>
          <CardTitle className="text-base">新建账号</CardTitle>
        </CardHeader>
        <CardContent>
          <form
            className="flex flex-col gap-4 sm:flex-row sm:items-end"
            onSubmit={(e) => {
              e.preventDefault()
              if (passphrase.length < 6) {
                setError('口令至少 6 位')
                return
              }
              setError(null)
              create.mutate()
            }}
          >
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="acc-name">名字</Label>
              <Input id="acc-name" value={name} onChange={(e) => setName(e.target.value)} required />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="acc-role">角色</Label>
              <Select id="acc-role" value={role} onChange={(e) => setRole(e.target.value)}>
                <option value="user">普通用户</option>
                <option value="admin">管理员</option>
              </Select>
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="acc-passphrase">口令</Label>
              <Input
                id="acc-passphrase"
                type="password"
                autoComplete="new-password"
                value={passphrase}
                onChange={(e) => setPassphrase(e.target.value)}
                required
              />
            </div>
            {/* Full width on a phone: the row above it is three stacked fields,
                and a button sized to its own label floats mid-column with no
                edge to line up against. */}
            <Button type="submit" className="max-md:w-full" disabled={create.isPending}>
              创建账号
            </Button>
          </form>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">已有账号</CardTitle>
        </CardHeader>
        <CardContent>
          {accountsLoading && (isMobile ? <ListSkeleton rows={3} label="正在加载账号" /> : <Skeleton className="h-24 w-full" />)}
          {/* Silently rendering an empty list would look like "no accounts
              exist" — on this page that invites creating a duplicate admin. */}
          {accountsFailed && <ErrorState hint="无法读取账号列表" error={accountsError} onRetry={() => void refetchAccounts()} />}
          {isMobile ? (
            <AccountList
              accounts={accounts ?? []}
              onConfigure={setAiUserId}
              onResetPassphrase={(id) => void handleResetPassphrase(id)}
              onDelete={(id) => void handleDelete(id)}
            />
          ) : (
            <ul className="flex flex-col divide-y divide-border">
              {(accounts ?? []).map((a) => (
                <li key={a.id} className="flex items-center justify-between gap-2 py-2">
                  <span className="text-sm">
                    {a.name}
                    <span className="ml-2 text-xs text-muted-foreground">
                      {a.role === 'admin' ? '管理员' : '普通用户'}
                    </span>
                  </span>
                  <span className="flex gap-2">
                    {/* Names the drawer's real scope: the TuShare token that
                        powers A-share quotes is in there too, and users hunt for
                        it under 全局设置 otherwise. */}
                    <Button type="button" variant="outline" onClick={() => setAiUserId(a.id)}>
                      AI 与数据源配置
                    </Button>
                    <Button type="button" variant="outline" onClick={() => void handleResetPassphrase(a.id)}>
                      重置口令
                    </Button>
                    <Button type="button" variant="destructive" onClick={() => handleDelete(a.id)}>
                      删除
                    </Button>
                  </span>
                </li>
              ))}
            </ul>
          )}
        </CardContent>
      </Card>

      <Sheet open={aiUserId !== null} onOpenChange={(open) => !open && setAiUserId(null)}>
        <SheetContent title="AI 与数据源配置" className="w-full max-w-2xl overflow-y-auto">
          <h2 className="mb-4 text-base font-semibold">AI 与数据源配置</h2>
          {aiUserId !== null && <AccountAIDrawer userId={aiUserId} />}
        </SheetContent>
      </Sheet>
    </div>
  )
}

function AccountAIDrawer({ userId }: { userId: string }) {
  const queryClient = useQueryClient()
  const { data, isLoading } = useQuery({
    queryKey: ['account-ai', userId],
    queryFn: () => getAccountAIConfig(userId),
  })
  const save = useMutation({
    mutationFn: (update: AIConfigUpdate) => updateAccountAIConfig(userId, update),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['account-ai', userId] })
      queryClient.invalidateQueries({ queryKey: ['me-ai-model'] })
    },
  })

  // A saved config can still be wrong (bad key, unreachable base URL); this
  // asks the model directly instead of waiting for an analysis to fail.
  const probe = useMutation({
    mutationFn: () => testAccountAIConfig(userId),
    onSuccess: (res) => toast.success(`连接正常（${res.model}）`),
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })

  if (isLoading) return <p className="text-sm text-muted-foreground">加载中…</p>
  return (
    <div className="space-y-4">
      <AIConfigForm
        initial={data}
        onSave={(update) => save.mutateAsync(update)}
        saving={save.isPending}
        saved={save.isSuccess}
        saveError={save.isError}
      />
      <div className="flex flex-wrap items-center gap-3 border-t border-border pt-3">
        <Button type="button" variant="outline" onClick={() => probe.mutate()} disabled={probe.isPending}>
          {probe.isPending ? '测试中…' : '测试连接'}
        </Button>
        {probe.data ? (
          <span className="text-sm text-muted-foreground">模型回复：{probe.data.reply || '（空）'}</span>
        ) : null}
        <span className="text-xs text-muted-foreground">测试使用已保存的配置，请先保存再测试。</span>
      </div>
    </div>
  )
}
