import { useEffect, useState } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Send } from 'lucide-react'
import { useAuth } from '@/components/auth-context'
import { AIDisclaimer } from '@/components/AIDisclaimer'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetTitle } from '@/components/ui/sheet'
import { getApiErrorMessage } from '@/lib/api'
import { assistantTurn, type Proposal } from '@/lib/assistant-api'
import { clearHistory, loadHistory, saveHistory, type ChatMessage } from '@/lib/assistant-history'
import { OPEN_ASSISTANT } from '@/lib/assistant-open'
import { getMyAIModel } from '@/lib/me-api'
import { ProposalCard } from './ProposalCard'

/**
 * One thing said. Proposals hang off the assistant's turn that produced them and
 * are deliberately not persisted: they are stateless server-side, so a proposal
 * restored from a previous session would be a confirm button for a figure nobody
 * can still see the reasoning for.
 */
type Bubble = { role: 'user' | 'assistant'; content: string; proposals?: Proposal[] }

/** Which book the user is looking at, as the URL says it. */
function portfolioIdFromPath(pathname: string): string {
  const matched = /^\/portfolios\/([^/?]+)/.exec(pathname)
  if (!matched) return ''
  // The create form is not a book, and sending "new" as an id would be a lie.
  return matched[1] === 'new' ? '' : matched[1]
}

const SUGGESTIONS = [
  '昨天买了 1000 块 110022',
  '把 005827 的金额改成 12000',
  '把 600519 加进候选池',
]

export function AssistantDrawer() {
  const [open, setOpen] = useState(false)
  const [bubbles, setBubbles] = useState<Bubble[]>(() => loadHistory())
  const [text, setText] = useState('')
  const [failure, setFailure] = useState('')
  const [lastAsked, setLastAsked] = useState('')
  const { pathname } = useLocation()
  const { user } = useAuth()

  const { data: aiModel, isSuccess: aiLoaded } = useQuery({ queryKey: ['me-ai-model'], queryFn: getMyAIModel })
  // Configured until the query settles, so the warning does not flash at users who
  // are in fact configured.
  const aiConfigured = aiLoaded ? aiModel.ready : true

  useEffect(() => {
    const onOpen = () => setOpen(true)
    window.addEventListener(OPEN_ASSISTANT, onOpen)
    return () => window.removeEventListener(OPEN_ASSISTANT, onOpen)
  }, [])

  // Persisted as an effect rather than inside each append, so there is one place
  // that decides what the stored copy is, and it is always the trimmed one.
  useEffect(() => {
    saveHistory(bubbles.map(({ role, content }) => ({ role, content })))
  }, [bubbles])

  // The history travels as a mutate argument rather than being read from state
  // inside mutationFn: send() appends the user's line in the same tick, and a
  // closure that picked it up would send the message twice — once as the message
  // and once as the last turn of its own history.
  const turn = useMutation({
    mutationFn: (args: { message: string; history: ChatMessage[] }) =>
      assistantTurn({
        message: args.message,
        portfolio_id: portfolioIdFromPath(pathname) || undefined,
        history: args.history,
      }),
    onSuccess: (result) =>
      setBubbles((current) => [
        ...current,
        { role: 'assistant', content: result.reply, proposals: result.proposals },
      ]),
    onError: (err) => setFailure(getApiErrorMessage(err)),
  })

  const send = (message: string) => {
    setFailure('')
    setLastAsked(message)
    const history = bubbles.map(({ role, content }) => ({ role, content }))
    setBubbles((current) => [...current, { role: 'user', content: message }])
    turn.mutate({ message, history })
  }

  const submit = () => {
    const message = text.trim()
    if (!message || turn.isPending || !aiConfigured) return
    setText('')
    send(message)
  }

  const forget = () => {
    setBubbles([])
    clearHistory()
    setFailure('')
  }

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetContent
        side="right"
        // title='' because this drawer renders its own visible SheetTitle: two
        // elements carrying the one id aria-labelledby points at is the bug the
        // primitive's opt-out exists for.
        title=""
        // Wider than the nav rail this primitive was built for: a proposal card has
        // editable fields in it, and 16rem is not enough to read a figure in.
        className="flex w-full flex-col gap-3 sm:w-[26rem] sm:max-w-[90vw]"
      >
        <div className="flex items-center justify-between gap-2 pr-10">
          <SheetTitle className="text-sm font-semibold">AI 助手</SheetTitle>
          <Button type="button" variant="ghost" size="sm" onClick={forget}>清空对话</Button>
        </div>

        {!aiConfigured && (
          <div className="rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-800 dark:border-amber-500/40 dark:bg-amber-950/40 dark:text-amber-200">
            {user?.role === 'admin' ? (
              <>尚未配置 AI，去 <Link to="/accounts" className="underline">账号管理</Link> 配置。</>
            ) : (
              '尚未配置 AI，请联系管理员在账号管理中为你配置。'
            )}
          </div>
        )}

        <div className="flex-1 space-y-3 overflow-y-auto">
          {bubbles.length === 0 && (
            <div className="space-y-2">
              <p className="text-sm text-muted-foreground">说一句就行，比如：</p>
              {SUGGESTIONS.map((suggestion) => (
                <button
                  key={suggestion}
                  type="button"
                  disabled={!aiConfigured}
                  className="block w-full rounded-md border border-border p-2 text-left text-sm hover:bg-accent disabled:opacity-50"
                  onClick={() => send(suggestion)}
                >
                  {suggestion}
                </button>
              ))}
            </div>
          )}

          {bubbles.map((bubble, idx) => (
            <div key={`${bubble.role}-${idx}`} className="space-y-2">
              <p
                className={
                  bubble.role === 'user'
                    ? 'ml-auto w-fit max-w-[85%] rounded-lg bg-primary px-3 py-2 text-sm text-primary-foreground'
                    : 'w-fit max-w-[95%] rounded-lg bg-muted px-3 py-2 text-sm'
                }
              >
                {bubble.content}
              </p>
              {bubble.proposals?.map((proposal, proposalIdx) => (
                <ProposalCard key={`${idx}-${proposalIdx}`} proposal={proposal} />
              ))}
            </div>
          ))}

          {turn.isPending && <p className="text-xs text-muted-foreground">正在想…</p>}

          {failure && (
            <div role="status" className="space-y-2 rounded-md border border-destructive/30 bg-destructive/5 p-2">
              {/* 「没连上」 and 「没听懂」 have to be different sentences. Reporting an
                  upstream outage as a comprehension failure sends the user off to
                  rewrite a message that was fine. */}
              <p className="text-sm text-destructive">AI 没连上：{failure}</p>
              <Button type="button" variant="outline" size="sm" onClick={() => send(lastAsked)} disabled={!lastAsked}>
                重试
              </Button>
            </div>
          )}
        </div>

        <form
          className="flex items-end gap-2"
          onSubmit={(event) => {
            event.preventDefault()
            submit()
          }}
        >
          <Input
            aria-label="跟助手说"
            placeholder="记一笔、改个数、加进观察名单…"
            value={text}
            onChange={(event) => setText(event.target.value)}
          />
          <Button type="submit" size="sm" disabled={!aiConfigured || turn.isPending}>
            <Send className="h-4 w-4" /> 发送
          </Button>
        </form>

        <AIDisclaimer />
      </SheetContent>
    </Sheet>
  )
}
