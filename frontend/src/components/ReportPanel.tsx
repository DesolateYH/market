import { Loader2 } from 'lucide-react'
import ReactMarkdown from 'react-markdown'

type ReportPanelProps = {
  report: string
  isAnalyzing: boolean
}

export function ReportPanel({ report, isAnalyzing }: ReportPanelProps) {
  if (!report && !isAnalyzing) {
    return (
      <section className="rounded-lg border border-dashed border-slate-300 bg-white p-8 text-center text-sm text-slate-500">
        配置模型并输入持仓后，分析报告会显示在这里。
      </section>
    )
  }

  return (
    <section className="min-h-[420px] rounded-lg border border-slate-200 bg-white p-5 shadow-sm">
      <h2 className="border-b border-slate-200 pb-3 text-lg font-semibold text-slate-950">AI 分析报告</h2>
      {isAnalyzing ? (
        <div className="flex h-72 flex-col items-center justify-center text-slate-400">
          <Loader2 className="mb-4 animate-spin" size={32} />
          <p>正在获取行情并生成分析...</p>
        </div>
      ) : (
        <div className="prose prose-slate mt-4 max-w-none">
          <ReactMarkdown>{report}</ReactMarkdown>
        </div>
      )}
    </section>
  )
}
