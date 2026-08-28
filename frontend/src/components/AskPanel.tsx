import { useRef, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'

import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { AIDisclaimer } from '@/components/AIDisclaimer'
import { askPortfolio, type AskTurn } from '@/lib/ask-api'
import { getApiErrorMessage, isAbortError } from '@/lib/api'

// Mirrors the server's MaxAskHistoryTurns. Sending more would be silently
// truncated there, and the input box should not imply otherwise.
const MAX_TURNS = 6

const SUGGESTIONS = [
  '我这个组合里哪个持仓风险最大？',
  '穿透之后我实际上重仓了哪几只股票？',
  '有没有两只基金其实买的是同一批东西？',
  '上次分析对这些持仓是什么判断？',
]

/**
 * AskPanel answers questions from a snapshot the server assembles.
 *
 * The conversation is deliberately not persisted: these are one-off explorations
 * ("哪个最危险", "那第二个呢"), and storing them would build a list nobody
 * returns to. It resets on navigation, which is the right lifetime for it.
 */
export function AskPanel({ portfolioId }: { portfolioId: string }) {
  const [question, setQuestion] = useState('')
  const [turns, setTurns] = useState<AskTurn[]>([])
  const [notes, setNotes] = useState<string[]>([])
  const [error, setError] = useState('')
  // The answer as it is being written. Cleared when a turn starts and when it
  // ends, so it is only ever the in-flight one.
  const [streaming, setStreaming] = useState('')
  // The model's reasoning for the in-flight turn, same lifetime as streaming.
  // Kept separate so it renders in its own (collapsible) block rather than
  // bleeding into the answer text.
  const [thought, setThought] = useState('')
  const inputRef = useRef<HTMLInputElement>(null)

  // Held in a ref rather than in state: aborting must not wait for a render,
  // and nothing on screen is derived from the controller itself.
  const inFlight = useRef<AbortController | null>(null)

  const ask = useMutation({
    mutationFn: (asked: string) => {
      const controller = new AbortController()
      inFlight.current = controller
      setStreaming('')
      setThought('')
      return askPortfolio(
        portfolioId,
        asked,
        turns.slice(-MAX_TURNS),
        controller.signal,
        (text) => setStreaming((prev) => prev + text),
        (text) => setThought((prev) => prev + text),
      )
    },
    onSuccess: (result, asked) => {
      setTurns((prev) => [...prev, { question: asked, answer: result.answer }])
      setNotes(result.context_notes ?? [])
      setQuestion('')
      inputRef.current?.focus()
    },
    // A stop is not a failure to report. The question is still in the box and
    // the reader is the one who ended it, so there is nothing to explain — and
    // an abort has no response, which without this check would have surfaced as
    // 「无法连接到服务器」 to someone whose connection was fine.
    onError: (err) => setError(isAbortError(err) ? '' : getApiErrorMessage(err)),
    onSettled: () => {
      inFlight.current = null
      setStreaming('')
      setThought('')
    },
  })

  const stop = () => {
    inFlight.current?.abort()
    inputRef.current?.focus()
  }

  const submit = (asked: string) => {
    const trimmed = asked.trim()
    if (!trimmed || ask.isPending) return
    setError('')
    ask.mutate(trimmed)
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>问一问这个组合</CardTitle>
      </CardHeader>
      <CardContent className="space-y-3">
        <p className="text-sm text-muted-foreground">
          回答只依据本组合当前的持仓、行情、穿透结果与最近的判断；这些数据里没有的，助理会直接说没有，不会替你猜。
          对话不会保存，离开页面就没了。
        </p>

        {turns.length > 0 ? (
          <ul className="space-y-3">
            {turns.map((turn, index) => (
              <li key={index} className="rounded-lg border border-border p-3">
                <p className="text-sm font-medium text-foreground">{turn.question}</p>
                <div className="prose prose-sm mt-2 max-w-none dark:prose-invert">
                  <ReactMarkdown remarkPlugins={[remarkGfm]}>{turn.answer}</ReactMarkdown>
                </div>
              </li>
            ))}
          </ul>
        ) : (
          <div className="flex flex-wrap gap-2">
            {SUGGESTIONS.map((suggestion) => (
              <Button
                key={suggestion}
                type="button"
                variant="outline"
                size="sm"
                onClick={() => submit(suggestion)}
                disabled={ask.isPending}
              >
                {suggestion}
              </Button>
            ))}
          </div>
        )}

        {/* The model's reasoning, shown while it's still working and dropped once
            the answer is done — it's process, not part of the record. */}
        {thought ? (
          <div className="rounded-lg border border-dashed border-muted-foreground/30 bg-muted/30 p-3">
            <p className="text-xs font-medium text-muted-foreground">AI 思考过程</p>
            <p className="mt-1 whitespace-pre-wrap text-xs text-muted-foreground">{thought}</p>
          </div>
        ) : null}

        {/* The answer as it arrives, in the same renderer the finished turn uses —
            otherwise the layout jumps the moment it stops streaming. */}
        {streaming ? (
          <div className="rounded-lg border border-dashed border-border p-3">
            <div className="prose prose-sm max-w-none dark:prose-invert">
              <ReactMarkdown remarkPlugins={[remarkGfm]}>{streaming}</ReactMarkdown>
            </div>
          </div>
        ) : null}

        <form
          className="flex gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            submit(question)
          }}
        >
          {/* aria-label rather than an sr-only <label>: the visible control here
              is the input itself, so it carries its own focus ring and needs no
              label element to take one on its behalf. */}
          <Input
            aria-label="向组合助理提问"
            ref={inputRef}
            value={question}
            onChange={(e) => setQuestion(e.target.value)}
            placeholder="例如：哪个持仓最危险？"
            maxLength={500}
            disabled={ask.isPending}
          />
          {/* The send button becomes the stop button rather than sitting next to
              one: only one of the two means anything at a given moment, and on a
              phone this row has no width to spare. */}
          {ask.isPending ? (
            <Button type="button" variant="outline" onClick={stop}>停止</Button>
          ) : (
            <Button type="submit" disabled={!question.trim()}>提问</Button>
          )}
        </form>

        <div aria-live="polite" className="sr-only">
          {ask.isPending ? '正在思考' : ''}
        </div>

        {error ? <p className="text-sm text-destructive">{error}</p> : null}

        {notes.length > 0 ? (
          // What the answer could not draw on is part of the answer. Without it
          // "没有相关资讯" and "资讯源这次没抓到" read the same.
          <div className="rounded-md border border-border bg-muted/40 p-3">
            <p className="text-xs font-medium text-foreground">本次回答可用的数据范围</p>
            <ul className="mt-1 list-disc space-y-0.5 pl-4 text-xs text-muted-foreground">
              {notes.map((note) => (
                <li key={note}>{note}</li>
              ))}
            </ul>
          </div>
        ) : null}

        <AIDisclaimer />
      </CardContent>
    </Card>
  )
}
