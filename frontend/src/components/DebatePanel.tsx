import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'

export type DebateTranscript = {
  bull: string
  bear: string
}

/**
 * DebatePanel shows both sides of the argument the report was written from.
 *
 * It is collapsed by default but never summarized away: the whole value of the
 * debate is that the bear case stays visible even when the judge sided with the
 * bull. A report that quietly absorbed the counter-argument into a 风险提示
 * paragraph is the single-voice report this replaces.
 */
export function DebatePanel({ debate, fellBack }: { debate: DebateTranscript; fellBack?: boolean }) {
  const hasBull = debate.bull.trim().length > 0
  const hasBear = debate.bear.trim().length > 0
  if (!hasBull && !hasBear) return null

  return (
    <Card>
      <CardHeader>
        <CardTitle>辩论过程</CardTitle>
      </CardHeader>
      <CardContent>
        {fellBack ? (
          <p className="mb-3 rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-800 dark:border-amber-500/40 dark:bg-amber-950/40 dark:text-amber-200">
            这次辩论没有跑完，上面的报告来自常规分析。下面是已经完成的部分。
          </p>
        ) : null}
        <details className="group">
          <summary className="cursor-pointer text-sm text-muted-foreground marker:text-muted-foreground">
            展开看多方与看空方的完整论证
          </summary>
          <div className="mt-3 grid gap-4 lg:grid-cols-2">
            <section>
              <h3 className="mb-2 text-sm font-medium text-[var(--up)]">看多方</h3>
              {hasBull ? (
                <div className="prose prose-sm max-w-none dark:prose-invert">
                  <ReactMarkdown remarkPlugins={[remarkGfm]}>{debate.bull}</ReactMarkdown>
                </div>
              ) : (
                <p className="text-sm text-muted-foreground">这一轮没有跑完，没有看多方论证。</p>
              )}
            </section>
            <section>
              <h3 className="mb-2 text-sm font-medium text-[var(--down)]">看空方</h3>
              {hasBear ? (
                <div className="prose prose-sm max-w-none dark:prose-invert">
                  <ReactMarkdown remarkPlugins={[remarkGfm]}>{debate.bear}</ReactMarkdown>
                </div>
              ) : (
                <p className="text-sm text-muted-foreground">这一轮没有跑完，没有看空方反驳。</p>
              )}
            </section>
          </div>
        </details>
      </CardContent>
    </Card>
  )
}
