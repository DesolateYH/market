import { useState } from 'react'
import type { FormEvent } from 'react'
import { Loader2 } from 'lucide-react'
import { changePassphrase } from '@/lib/auth-api'
import { getApiErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Sheet, SheetContent } from '@/components/ui/sheet'
import { FormError } from '@/components/ui/form-error'

export function ChangePassphraseDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent title="修改口令">
        <h2 className="mb-4 mt-1 text-base font-semibold text-foreground">修改口令</h2>
        {/* Mount the form only while open so its state (success/error/inputs)
            starts fresh on every open — the dialog itself stays mounted. */}
        {open ? <PassphraseForm /> : null}
      </SheetContent>
    </Sheet>
  )
}

function PassphraseForm() {
  const [oldPassphrase, setOldPassphrase] = useState('')
  const [newPassphrase, setNewPassphrase] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [done, setDone] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    setSubmitting(true)
    try {
      await changePassphrase(oldPassphrase, newPassphrase)
      setDone(true)
      setOldPassphrase('')
      setNewPassphrase('')
    } catch (err) {
      setError(getApiErrorMessage(err))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form className="flex flex-col gap-4" onSubmit={handleSubmit}>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="old-passphrase">当前口令</Label>
        <Input
          id="old-passphrase"
          type="password"
          autoComplete="current-password"
          value={oldPassphrase}
          onChange={(e) => setOldPassphrase(e.target.value)}
          required
        />
      </div>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="new-passphrase">新口令</Label>
        <Input
          id="new-passphrase"
          type="password"
          autoComplete="new-password"
          value={newPassphrase}
          onChange={(e) => setNewPassphrase(e.target.value)}
          required
        />
      </div>
      {/* Focus stays on 保存, so both outcomes need announcing. */}
      <FormError error={error} />
      {done ? <p role="status" className="text-sm text-emerald-600 dark:text-emerald-400">口令已更新</p> : null}
      <Button type="submit" disabled={submitting} className="mt-1">
        {submitting ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : null}
        保存
      </Button>
    </form>
  )
}
