import { useEffect, useRef, useState } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { useMutation, useQuery } from '@tanstack/react-query'
import { ImagePlus, Send, Square } from 'lucide-react'
import { useAuth } from '@/components/auth-context'
import { useTaskCenter } from '@/components/task-center-context'
import { AIDisclaimer } from '@/components/AIDisclaimer'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetTitle } from '@/components/ui/sheet'
import { useIsMobile } from '@/hooks/use-mobile'
import { useViewportHeight } from '@/mobile/use-viewport-height'
import { getApiErrorMessage, isAbortError } from '@/lib/api'
import { assistantTurn, assistantTurnWithImage, type Proposal } from '@/lib/assistant-api'
import { compressScreenshot } from '@/lib/compress-screenshot'
import { clearHistory, loadHistory, saveHistory, type ChatMessage } from '@/lib/assistant-history'
import { OPEN_ASSISTANT } from '@/lib/assistant-open'
import { getMyAIModel } from '@/lib/me-api'
import { getPortfolioImportPreview } from '@/lib/portfolio-import-api'
import { ProposalCard } from './ProposalCard'

/**
 * One thing said. Proposals hang off the assistant's turn that produced them and
 * are deliberately not persisted: they are stateless server-side, so a proposal
 * restored from a previous session would be a confirm button for a figure nobody
 * can still see the reasoning for.
 */
type Bubble = { role: 'user' | 'assistant'; content: string; proposals?: Proposal[] }

/** A recognition this drawer is waiting on. Not persisted: it belongs to this tab. */
type PendingImport = { taskId: string; importId: string; portfolioId: string }

/** Which book the user is looking at, as the URL says it. */
function portfolioIdFromPath(pathname: string): string {
  const matched = /^\/portfolios\/([^/?]+)/.exec(pathname)
  if (!matched) return ''
  // The create form is not a book, and sending "new" as an id would be a lie.
  return matched[1] === 'new' ? '' : matched[1]
}

// The only place the drawer says what it can do, so the account-wide question is
// listed too: nothing else on screen hints that it no longer needs a portfolio.
const SUGGESTIONS = [
  '昨天买了 1000 块 110022',
  '把 005827 的金额改成 12000',
  '把 600519 加进候选池',
  '我一共交了多少手续费',
]

export function AssistantDrawer() {
  const isMobile = useIsMobile()
  const viewportHeight = useViewportHeight()
  const [open, setOpen] = useState(false)
  const [bubbles, setBubbles] = useState<Bubble[]>(() => loadHistory())
  const [text, setText] = useState('')
  const [failure, setFailure] = useState('')
  const [lastAsked, setLastAsked] = useState('')
  const [pending, setPending] = useState<PendingImport | null>(null)
  // Kept so 「这是交易记录」 can re-read the same picture without asking for the file
  // again. Lost on reload, which is why the switch disappears then.
  const [picture, setPicture] = useState<File | null>(null)
  // One collect per import: a second fetch would replace rows the user has since
  // typed codes into.
  const collected = useRef<Set<string>>(new Set())
  const { getTask } = useTaskCenter()
  const { pathname } = useLocation()
  const { user } = useAuth()

  const { data: aiModel, isSuccess: aiLoaded } = useQuery({ queryKey: ['me-ai-model'], queryFn: getMyAIModel })
  // Configured until the query settles, so the warning does not flash at users who
  // are in fact configured.
  const aiConfigured = aiLoaded ? aiModel.ready : true
  const importTask = getTask(pending?.taskId)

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
  // In a ref, not in state: aborting must not wait for a render, and nothing on
  // screen is derived from the controller itself.
  const inFlight = useRef<AbortController | null>(null)
  // What the turn currently in flight was, so stop() can offer it back. A ref
  // for the same reason: it is read at the moment of the press, not rendered.
  const inFlightAsk = useRef<{ message: string; file: File | null; intent?: string } | null>(null)
  /**
   * What was called off, and enough to send it again. Set only by stop().
   *
   * Distinct from `failure` because a stop is not a fault and must not appear
   * inside the red 「AI 没连上」 box. Plain data rather than a closure: a stored
   * callback would capture the `bubbles` of the render it was made in, and after
   * a rollback that is no longer what the next history should be built from.
   */
  const [stopped, setStopped] = useState<{ message: string; file: File | null; intent?: string } | null>(null)
  /**
   * The reply as it is being written.
   *
   * Only the two question intents produce prose, so this stays empty for a turn
   * that comes back as cards — and it stays empty for the router call that runs
   * first, which is why 「正在想…」 is still what the reader sees for the opening
   * stretch of every turn.
   */
  const [streaming, setStreaming] = useState('')

  const turn = useMutation({
    mutationFn: (args: { message: string; history: ChatMessage[] }) => {
      const controller = new AbortController()
      inFlight.current = controller
      setStreaming('')
      return assistantTurn({
        message: args.message,
        portfolio_id: portfolioIdFromPath(pathname) || undefined,
        history: args.history,
      }, controller.signal, (text) => setStreaming((prev) => prev + text))
    },
    onSuccess: (result) =>
      setBubbles((current) => [
        ...current,
        { role: 'assistant', content: result.reply, proposals: result.proposals },
      ]),
    // An abort has no response, so without this check it came out of
    // getApiErrorMessage as 「无法连接到服务器」 — a fault report for something
    // the reader chose to do. stop() has already said what happened.
    onError: (err) => { if (!isAbortError(err)) setFailure(getApiErrorMessage(err)) },
    onSettled: () => {
      inFlight.current = null
      setStreaming('')
    },
  })

  const send = (message: string) => {
    setFailure('')
    setStopped(null)
    setLastAsked(message)
    const history = bubbles.map(({ role, content }) => ({ role, content }))
    setBubbles((current) => [...current, { role: 'user', content: message }])
    inFlightAsk.current = { message, file: null }
    turn.mutate({ message, history })
  }

  /**
   * Calls off whatever is in flight and puts the question back where it came
   * from.
   *
   * The user's line is rolled off `bubbles` on purpose. send() appends it before
   * the request goes out and the next turn's history is computed from `bubbles`,
   * so leaving it there would make a resend send the question twice — once as
   * the message and once as the last turn of its own history, which is the shape
   * the comment above `turn` warns about. It comes back when the resend runs.
   */
  const stop = () => {
    inFlight.current?.abort()
    setBubbles((current) => {
      const last = current[current.length - 1]
      return last?.role === 'user' ? current.slice(0, -1) : current
    })
    setStopped(inFlightAsk.current)
  }

  const resend = () => {
    if (!stopped) return
    if (stopped.file) sendPicture(stopped.file, stopped.intent, stopped.message)
    else send(stopped.message)
  }

  const upload = useMutation({
    mutationFn: async (args: { file: File; message: string; history: ChatMessage[]; intent?: string }) => {
      const controller = new AbortController()
      inFlight.current = controller
      return assistantTurnWithImage({
        message: args.message,
        portfolio_id: portfolioIdFromPath(pathname) || undefined,
        intent: args.intent,
        history: args.history,
        // Re-encoded first: smaller and faster over the wire, and a scrolling
        // PNG capture can exceed even the server's 18MB cap on its own.
        image: await compressScreenshot(args.file),
      }, controller.signal)
    },
    onSuccess: (result) => {
      setBubbles((current) => [
        ...current,
        { role: 'assistant', content: result.reply, proposals: result.proposals },
      ])
      // Only a queued recognition gives both ids; a trade reading answers inline.
      if (result.task_id && result.import_id) {
        setPending({
          taskId: result.task_id,
          importId: result.import_id,
          portfolioId: portfolioIdFromPath(pathname),
        })
      } else {
        setPending(null)
      }
    },
    onError: (err) => { if (!isAbortError(err)) setFailure(getApiErrorMessage(err)) },
    onSettled: () => { inFlight.current = null },
  })

  // `saidOverride` is how a resend keeps the sentence the picture was sent with:
  // the input has been cleared by then, so reading `text` again would drop it.
  const sendPicture = (file: File, intent?: string, saidOverride?: string) => {
    setFailure('')
    setStopped(null)
    setPicture(file)
    setPending(null)
    const said = saidOverride ?? text.trim()
    const history = bubbles.map(({ role, content }) => ({ role, content }))
    setBubbles((current) => [
      ...current,
      { role: 'user', content: said === '' ? '（发了一张截图）' : said },
    ])
    setText('')
    inFlightAsk.current = { message: said, file, intent }
    upload.mutate({ file, message: said, history, intent })
  }

  // Recognition finishes in the task centre, so this is the drawer noticing rather
  // than the drawer waiting: the same thing that lets a reload pick it back up.
  useEffect(() => {
    if (!pending || !importTask) return
    // A failed recognition is rendered from the task itself rather than appended
    // here: it is a view of the task's status, not a separate event, and setting
    // state synchronously in an effect body is the cascading-render smell eslint
    // rejects. Only the success path sets state, and it does so in a callback.
    if (importTask.status !== 'succeeded' || collected.current.has(pending.importId)) return

    collected.current.add(pending.importId)
    const { importId, portfolioId } = pending
    let alive = true
    getPortfolioImportPreview(importId)
      .then((preview) => {
        if (!alive) return
        setBubbles((current) => [
          ...current,
          {
            role: 'assistant',
            content: '识别完了，去导入预览里确认代码就行。',
            proposals: [{
              kind: 'import_holdings',
              summary: '我理解成：持仓截图',
              portfolio_id: portfolioId || undefined,
              // The count comes from the preview: when the turn answered, recognition
              // had not run yet, so the server could not have known it.
              import: { import_id: importId, recognized: preview.items.length, warnings: preview.warnings },
            }],
          },
        ])
        setPending(null)
      })
      .catch((err: unknown) => {
        if (!alive) return
        setBubbles((current) => [
          ...current,
          { role: 'assistant', content: `识别结果取不回来了：${getApiErrorMessage(err)}` },
        ])
        setPending(null)
      })
    return () => {
      alive = false
    }
  }, [pending, importTask])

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
        // This drawer is the app's入口 for typing on a phone — the bottom bar's
        // raised middle button opens it — and `inset-y-0` pins it to the LAYOUT
        // viewport, which the soft keyboard does not shrink. So the keyboard
        // covered the text field and the send button, i.e. the whole point of
        // opening it. Measuring against the visual viewport instead puts the
        // composer directly above the keys. With top, bottom and height all set,
        // CSS drops `bottom`, so the panel keeps its top edge and gives up the
        // height the keyboard took.
        //
        // Only on a phone, and only where visualViewport exists; a desktop drawer
        // has no keyboard to dodge and would just be pinned to nothing.
        style={isMobile && viewportHeight != null ? { height: viewportHeight } : undefined}
      >
        {/* The reserve is for the panel's own close button, absolutely positioned
          over this row: 12px from the edge plus its width. It is 44px wide on a
          phone, so the desktop's 40px leaves 清空对话 abutting it. */}
      <div className="flex items-center justify-between gap-2 pr-10 max-md:pr-14">
          <SheetTitle className="text-sm font-semibold">AI 助手</SheetTitle>
          {/* The only control in this row, and the only way out of a long
              conversation. `sm` is 40px below md, so a press aimed at its top
              edge landed in the gap and did nothing. */}
          <Button type="button" variant="ghost" size="sm" className="max-md:h-11" onClick={forget}>清空对话</Button>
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
                  // Four targets stacked 8px apart, and the first thing a new
                  // reader presses on a phone: p-2 around one line is 38px, and
                  // a press that misses sends the neighbouring question rather
                  // than nothing. min-h, not h — these wrap on a narrow screen.
                  className="flex w-full items-center rounded-md border border-border p-2 text-left text-sm hover:bg-accent disabled:opacity-50 max-md:min-h-11"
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

          {/* The reply as it arrives, in the assistant bubble's own styling so it
              does not reflow when the turn lands. Until the first word there is
              nothing to show: the router call runs first and streams nothing, and
              the model itself is silent while it thinks. */}
          {turn.isPending && (streaming
            ? <p className="w-fit max-w-[95%] rounded-lg bg-muted px-3 py-2 text-sm">{streaming}</p>
            : <p className="text-xs text-muted-foreground">正在想…</p>)}
          {upload.isPending && <p className="text-xs text-muted-foreground">正在上传截图…</p>}

          {pending && (
            <div role="status" className="space-y-2 rounded-md border border-border p-2">
              {importTask?.status === 'failed' || importTask?.status === 'canceled' ? (
                <p className="text-sm text-destructive">
                  这张截图没识别出来：{importTask.error || '未记录原因'}
                </p>
              ) : (
                <p className="text-xs text-muted-foreground">
                  {importTask?.stage_message || '正在识别截图…'}
                </p>
              )}
              {/* 带图而文字沉默时只能猜，所以把另一种读法摆在旁边。猜错只损失一次识别。 */}
              {picture && (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="max-md:h-11"
                  onClick={() => sendPicture(picture, 'add_trade')}
                >
                  这是交易记录
                </Button>
              )}
            </div>
          )}

          {/* Grey, not red, and no 「AI 没连上」: nothing broke — the reader
              ended it, and the question is one press from going back out. */}
          {stopped && (
            <div role="status" className="space-y-2 rounded-md border border-border bg-muted/40 p-2">
              <p className="text-sm text-muted-foreground">
                已停止：{stopped.message || '（发了一张截图）'}
              </p>
              <Button type="button" variant="outline" size="sm" className="max-md:h-11" onClick={resend}>
                重新发送
              </Button>
            </div>
          )}

          {failure && (
            <div role="status" className="space-y-2 rounded-md border border-destructive/30 bg-destructive/5 p-2">
              {/* 「没连上」 and 「没听懂」 have to be different sentences. Reporting an
                  upstream outage as a comprehension failure sends the user off to
                  rewrite a message that was fine. */}
              <p className="text-sm text-destructive">AI 没连上：{failure}</p>
              <Button type="button" variant="outline" size="sm" className="max-md:h-11" onClick={() => send(lastAsked)} disabled={!lastAsked}>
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
          {/* A square, written out, because this box had no width of its own.
              Its one in-flow child is the 16px icon — the file input is sr-only,
              i.e. absolutely positioned, so it and the gap contributed nothing —
              which made it 34px wide against a 44px field with an 8px gap: a
              press 12px right of the icon cleared the label and the gap and
              opened the keyboard instead of the picker. A height alone would
              have left that axis exactly as it was.

              Spelled `size-9` rather than left to the padding so that
              lib/mobile-touch-target.test.ts can finally see it: that scan needs
              both axes written down before it will judge a box at all. */}
          <label className="inline-flex size-9 max-md:size-11 shrink-0 cursor-pointer items-center justify-center rounded-md border border-input text-sm hover:bg-accent focus-within:ring-2 focus-within:ring-ring">
            <ImagePlus className="h-4 w-4" />
            <input
              aria-label="上传截图"
              type="file"
              accept="image/png,image/jpeg"
              className="sr-only"
              disabled={!aiConfigured || upload.isPending}
              onChange={(event) => {
                const file = event.target.files?.[0]
                // Cleared so picking the same file twice fires again.
                event.target.value = ''
                if (file) sendPicture(file)
              }}
            />
          </label>
          <Input
            aria-label="跟助手说"
            placeholder="记一笔、改个数、加进观察名单…"
            value={text}
            onChange={(event) => setText(event.target.value)}
          />
          {/* The send button becomes the stop button rather than sitting beside
              one: only one of the two means anything at a given moment.
              `max-md:h-11` on both: `sm` is 40px below md, and this is the press
              every turn needs, at the edge of the screen next to a 44px field. */}
          {turn.isPending || upload.isPending ? (
            <Button type="button" size="sm" variant="outline" className="max-md:h-11" onClick={stop}>
              <Square className="h-4 w-4" /> 停止
            </Button>
          ) : (
            <Button type="submit" size="sm" className="max-md:h-11" disabled={!aiConfigured}>
              <Send className="h-4 w-4" /> 发送
            </Button>
          )}
        </form>

        <AIDisclaimer />
      </SheetContent>
    </Sheet>
  )
}
