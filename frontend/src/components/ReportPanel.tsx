import { Loader2 } from 'lucide-react'
import ReactMarkdown from 'react-markdown'

type ReportPanelProps = {
  report: string
  isAnalyzing: boolean
}

export function ReportPanel({ report, isAnalyzing }: ReportPanelProps) {
  if (!report && !isAnalyzing) {
    return (
      <section className="rounded-lg border border-dashed border-border bg-card p-8 text-center text-sm text-muted-foreground">
        配置模型并输入持仓后，分析报告会显示在这里。
      </section>
    )
  }

  return (
    <section className="min-h-[420px] rounded-lg border border-border bg-card p-5 shadow-sm">
      <h2 className="border-b border-border pb-3 text-lg font-semibold text-foreground">AI 分析报告</h2>
      {isAnalyzing ? (
        <div className="flex h-72 flex-col items-center justify-center text-muted-foreground">
          <Loader2 className="mb-4 animate-spin" size={32} />
          <p>正在获取行情并生成分析...</p>
        </div>
      ) : (
        <div className="markdown mt-4">
          <ReactMarkdown>{report}</ReactMarkdown>
        </div>
      )}
    </section>
  )
}
