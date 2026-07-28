import { Check, Copy, Download, Loader2 } from 'lucide-react'
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'

import { AIDisclaimer } from '@/components/AIDisclaimer'
import { Button } from '@/components/ui/button'
import { copyReportMarkdown, downloadReportMarkdown } from '@/lib/report-export'
import type { AnalysisProgress, AnalysisStage } from '@/types'

const STAGES: { key: AnalysisStage; label: string }[] = [
  { key: 'quotes', label: '获取行情' },
  { key: 'sources', label: '收集资讯' },
  { key: 'ai', label: 'AI 生成报告' },
]

type StageState = 'done' | 'active' | 'pending'

function StageList({ progress }: { progress: AnalysisProgress }) {
  const activeIndex = STAGES.findIndex((s) => s.key === progress.stage)
  return (
    <ul className="flex h-72 flex-col items-start justify-center gap-4 self-center">
      {STAGES.map((stage, index) => {
        const state: StageState = index < activeIndex ? 'done' : index === activeIndex ? 'active' : 'pending'
        return (
          <li
            key={stage.key}
            data-testid={`stage-${stage.key}`}
            data-state={state}
            className={
              state === 'active'
                ? 'flex items-center gap-3 text-foreground'
                : state === 'done'
                  ? 'flex items-center gap-3 text-muted-foreground'
                  : 'flex items-center gap-3 text-muted-foreground/50'
            }
          >
            {state === 'done' ? (
              <Check size={18} className="text-emerald-600" />
            ) : state === 'active' ? (
              <Loader2 size={18} className="animate-spin text-primary" />
            ) : (
              <span className="inline-block size-[18px] rounded-full border-2 border-current opacity-40" />
            )}
            <span className="text-sm font-medium">{stage.label}</span>
            {state === 'active' && progress.message ? (
              <span className="text-xs text-muted-foreground">{progress.message}</span>
            ) : null}
          </li>
        )
      })}
    </ul>
  )
}

type ReportPanelProps = {
  report: string
  isAnalyzing: boolean
  progress?: AnalysisProgress | null
}

export function ReportPanel({ report, isAnalyzing, progress }: ReportPanelProps) {
  if (!report && !isAnalyzing) {
    return (
      <section className="rounded-lg border border-dashed border-border bg-card p-8 text-center text-sm text-muted-foreground">
        配置模型并输入持仓后，分析报告会显示在这里。
      </section>
    )
  }

  return (
    <section className="min-h-[420px] rounded-lg border border-border bg-card p-5 shadow-sm">
      <div className="flex items-center justify-between border-b border-border pb-3">
        <h2 className="text-lg font-semibold text-foreground">AI 分析报告</h2>
        {report && !isAnalyzing ? (
          <div className="flex gap-2">
            <Button variant="outline" size="sm" onClick={() => copyReportMarkdown(report)}>
              <Copy className="h-4 w-4" /> 复制
            </Button>
            <Button variant="outline" size="sm" onClick={() => downloadReportMarkdown(report)}>
              <Download className="h-4 w-4" /> 下载
            </Button>
          </div>
        ) : null}
      </div>
      {isAnalyzing ? (
        progress ? (
          <div className="flex justify-center">
            <StageList progress={progress} />
          </div>
        ) : (
          <div className="flex h-72 flex-col items-center justify-center text-muted-foreground">
            <Loader2 className="mb-4 animate-spin" size={32} />
            <p>正在准备分析...</p>
          </div>
        )
      ) : (
        <div className="markdown mt-4">
          <ReactMarkdown remarkPlugins={[remarkGfm]}>{report}</ReactMarkdown>
          <AIDisclaimer />
        </div>
      )}
    </section>
  )
}
