/* eslint-disable react-refresh/only-export-components -- shadcn-style primitive re-export file */
import * as React from 'react'
import * as DialogPrimitive from '@radix-ui/react-dialog'
import { X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { FormError } from '@/components/ui/form-error'

export const Dialog = DialogPrimitive.Root
export const DialogTrigger = DialogPrimitive.Trigger
export const DialogClose = DialogPrimitive.Close

export const DialogContent = React.forwardRef<
  React.ComponentRef<typeof DialogPrimitive.Content>,
  React.ComponentPropsWithoutRef<typeof DialogPrimitive.Content>
>(({ className, children, ...props }, ref) => (
  <DialogPrimitive.Portal>
    <DialogPrimitive.Overlay className="fixed inset-0 z-40 bg-black/40 data-[state=open]:animate-in data-[state=open]:fade-in" />
    <DialogPrimitive.Content
      ref={ref}
      className={cn(
        'fixed z-50 overflow-y-auto border-border bg-background p-5 shadow-lg focus:outline-hidden',
        // max-h + scroll: a long confirmation body (the cost write-back explains
        // four outcomes) is taller than a phone in landscape, and a dialog that
        // overflows puts its own buttons off-screen.
        //
        // dvh rather than vh, and the insets subtracted: inside an edge-to-edge
        // Android WebView 100vh is the whole screen including the strip the status
        // bar sits on, so a full-height dialog centred with a 1rem margin put its
        // first line under the clock. The insets are 0 everywhere else.
        'max-h-[calc(100dvh-2rem-var(--sa-top)-var(--sa-bottom))]',
        // A phone gets a panel on the bottom edge, not a box in the middle of the
        // screen. Held in one hand, the middle is where the buttons are and the
        // bottom third is where the thumb reaches — so every confirmation was a
        // two-handed stretch, including the destructive ones, which is exactly
        // where a stretch becomes a mis-tap. Rounded on the top corners only,
        // because the bottom two are off the screen. It rises from the edge
        // rather than fading in over the page.
        'max-md:inset-x-0 max-md:bottom-0 max-md:rounded-t-2xl max-md:border-t max-md:pb-[calc(1.25rem+var(--sa-bottom))]',
        'max-md:data-[state=open]:animate-in max-md:data-[state=open]:slide-in-from-bottom-4',
        // Above `md` a bottom sheet would be a 1400px strip along the foot of a
        // monitor, so the desktop keeps the centred box.
        'md:left-1/2 md:top-1/2 md:w-[calc(100vw-2rem)] md:max-w-md md:-translate-x-1/2 md:-translate-y-1/2 md:rounded-lg md:border',
        className,
      )}
      {...props}
    >
      {/* The grab bar. Purely a signal of which edge this came from — nothing
          drags — so it is hidden from the accessibility tree and from a desktop,
          where the panel is not on an edge at all. */}
      <div aria-hidden className="mx-auto mb-3 h-1 w-9 rounded-full bg-border md:hidden" />
      {children}
      <DialogPrimitive.Close
        // 32px is a pointer measurement. On a phone this dialog is a panel on
        // the bottom edge and the X is one of its two ways out (the other is the
        // overlay above it), so it gets the same 44px as everything else here.
        className="absolute right-3 top-3 inline-flex h-8 w-8 items-center justify-center rounded-md text-muted-foreground hover:bg-accent focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring max-md:size-11"
        aria-label="关闭"
      >
        <X className="h-4 w-4" />
      </DialogPrimitive.Close>
    </DialogPrimitive.Content>
  </DialogPrimitive.Portal>
))
DialogContent.displayName = 'DialogContent'

export const DialogTitle = React.forwardRef<
  React.ComponentRef<typeof DialogPrimitive.Title>,
  React.ComponentPropsWithoutRef<typeof DialogPrimitive.Title>
>(({ className, ...props }, ref) => (
  // The right padding is the room the close button sits in — 12px from the edge
  // plus its own width, less the content's p-5. It is 44px wide on a phone, so
  // the desktop's pr-8 left the tail of a long first line inside its hit box.
  <DialogPrimitive.Title
    ref={ref}
    className={cn('pr-8 text-base font-semibold text-foreground max-md:pr-11', className)}
    {...props}
  />
))
DialogTitle.displayName = 'DialogTitle'

export const DialogDescription = React.forwardRef<
  React.ComponentRef<typeof DialogPrimitive.Description>,
  React.ComponentPropsWithoutRef<typeof DialogPrimitive.Description>
>(({ className, ...props }, ref) => (
  <DialogPrimitive.Description ref={ref} className={cn('mt-2 whitespace-pre-line text-sm text-muted-foreground', className)} {...props} />
))
DialogDescription.displayName = 'DialogDescription'

export type ConfirmOptions = {
  title: string
  description?: string
  confirmLabel?: string
  cancelLabel?: string
  /** Renders the confirm button as destructive. Use for anything with no undo. */
  destructive?: boolean
}

/**
 * An in-app replacement for window.confirm.
 *
 * The native dialog is what this app used everywhere, and it has three problems
 * that matter here: it renders in the OS chrome so it ignores dark mode and the
 * app's own wording style; it cannot carry more than one paragraph of plain
 * text, which the destructive actions here genuinely need; and browsers suppress
 * it when it is called after an await, which silently turns "ask first" into
 * "just do it".
 *
 * Usage keeps the call site reading like the native one:
 *
 *   const { confirm, confirmDialog } = useConfirm()
 *   ...
 *   if (await confirm({ title: '删除这条流水？' })) del.mutate(id)
 *   ...
 *   return <>{confirmDialog}...</>
 */
export function useConfirm() {
  const [pending, setPending] = React.useState<{
    options: ConfirmOptions
    resolve: (value: boolean) => void
  } | null>(null)

  const confirm = React.useCallback(
    (options: ConfirmOptions) => new Promise<boolean>((resolve) => setPending({ options, resolve })),
    [],
  )

  const settle = (value: boolean) => {
    setPending((current) => {
      current?.resolve(value)
      return null
    })
  }

  const options = pending?.options
  const confirmDialog = (
    // Dismissing by Esc, overlay click or the X all resolve false — the same
    // answer the cancel button gives, so no caller can be left awaiting forever.
    <Dialog open={pending != null} onOpenChange={(open) => { if (!open) settle(false) }}>
      <DialogContent aria-describedby={options?.description ? undefined : ''}>
        <DialogTitle>{options?.title}</DialogTitle>
        {options?.description && <DialogDescription>{options.description}</DialogDescription>}
        <div className="mt-4 flex flex-wrap justify-end gap-2">
          <Button variant="outline" size="sm" onClick={() => settle(false)}>
            {options?.cancelLabel ?? '取消'}
          </Button>
          <Button
            variant={options?.destructive ? 'destructive' : 'default'}
            size="sm"
            onClick={() => settle(true)}
          >
            {options?.confirmLabel ?? '确认'}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  )

  return { confirm, confirmDialog }
}

export type PromptOptions = {
  title: string
  description?: string
  label: string
  placeholder?: string
  initialValue?: string
  /** 'password' keeps a new passphrase off the screen while it is typed. */
  type?: 'text' | 'password'
  confirmLabel?: string
  /** Returns a message to show, or '' when the value is acceptable. */
  validate?: (value: string) => string
}

/**
 * An in-app replacement for window.prompt, resolving to the entered string or
 * null if dismissed.
 *
 * Beyond everything wrong with window.confirm, prompt has one more: it cannot
 * mask what is typed, so the account page was showing a new passphrase in clear
 * text on screen. It also cannot validate — the rejection had to come after the
 * box closed, by which point what the user typed was gone.
 */
export function usePrompt() {
  const [pending, setPending] = React.useState<{
    options: PromptOptions
    resolve: (value: string | null) => void
  } | null>(null)
  const [value, setValue] = React.useState('')
  const [error, setError] = React.useState('')

  const prompt = React.useCallback(
    (options: PromptOptions) =>
      new Promise<string | null>((resolve) => {
        setValue(options.initialValue ?? '')
        setError('')
        setPending({ options, resolve })
      }),
    [],
  )

  const settle = (result: string | null) => {
    setPending((current) => {
      current?.resolve(result)
      return null
    })
  }

  const submit = () => {
    const trimmed = value.trim()
    const message = pending?.options.validate?.(trimmed) ?? (trimmed === '' ? '请填写内容' : '')
    if (message) {
      setError(message)
      return
    }
    settle(trimmed)
  }

  const options = pending?.options
  const promptDialog = (
    <Dialog open={pending != null} onOpenChange={(open) => { if (!open) settle(null) }}>
      <DialogContent aria-describedby={options?.description ? undefined : ''}>
        <DialogTitle>{options?.title}</DialogTitle>
        {options?.description && <DialogDescription>{options.description}</DialogDescription>}
        <form
          className="mt-3 space-y-2"
          onSubmit={(event) => { event.preventDefault(); submit() }}
        >
          <label className="block text-sm font-medium text-foreground" htmlFor="prompt-dialog-input">
            {options?.label}
          </label>
          {/* The shared Input, not a copy of its classes: this field had been
              hand-rolled from one, which is how it missed the phone sizing —
              14px text, which makes iOS zoom the page the moment it is focused,
              and a 40px target. What gets typed here is a new passphrase. */}
          <Input
            id="prompt-dialog-input"
            autoFocus
            type={options?.type ?? 'text'}
            value={value}
            placeholder={options?.placeholder}
            onChange={(event) => { setValue(event.target.value); setError('') }}
          />
          {/* Inline, and while the value is still there to fix — the native
              prompt could only reject after it had thrown the input away. */}
          <FormError error={error} />
          <div className="flex flex-wrap justify-end gap-2 pt-1">
            <Button type="button" variant="outline" size="sm" onClick={() => settle(null)}>取消</Button>
            <Button type="submit" size="sm">{options?.confirmLabel ?? '确定'}</Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )

  return { prompt, promptDialog }
}
