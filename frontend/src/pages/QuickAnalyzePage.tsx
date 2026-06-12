import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'

import { HoldingsEditor } from '@/components/HoldingsEditor'
import { ReportPanel } from '@/components/ReportPanel'
import { SourceResultsPanel } from '@/components/SourceResultsPanel'
import { SummaryCard } from '@/components/SummaryCard'
import { getApiErrorMessage } from '@/lib/api'
import { analyzePortfolioStream } from '@/lib/analyze-stream'
import { fetchSettings, isAIConfigReady, type SettingsView } from '@/lib/settings-api'
import { parseHoldingDrafts } from '@/lib/holdings'
import type { AnalysisProgress, HoldingDraft, PortfolioAnalysis } from '@/types'

export function QuickAnalyzePage() {
  const { data: settings } = useQuery<SettingsView>({ queryKey: ['settings'], queryFn: fetchSettings })

  const [holdings, setHoldings] = useState<HoldingDraft[]>([{ code: '', amount: '' }])
  const [isAnalyzing, setIsAnalyzing] = useState(false)
  const [progress, setProgress] = useState<AnalysisProgress | null>(null)
  const [analysis, setAnalysis] = useState<PortfolioAnalysis | null>(null)
  const [error, setError] = useState('')

  const aiConfigured = isAIConfigReady(settings?.ai_config)

  const handleAnalyze = async () => {
    if (!aiConfigured) {
      setError('请先在 /settings 配置 AI')
      return
    }
    const parsed = parseHoldingDrafts(holdings)
    if (parsed.error) {
      setError(parsed.error)
      return
    }
    setIsAnalyzing(true)
    setProgress(null)
    setError('')
    setAnalysis(null)
    try {
      const response = await analyzePortfolioStream(
        {
          holdings: parsed.holdings,
          ai_config: {
            base_url: settings!.ai_config.base_url,
            api_key: '', // backend fills from settings
            model_name: settings!.ai_config.model_name,
            tushare_token: '',
            provider: settings!.ai_config.provider,
            acp_config: settings!.ai_config.acp_config,
          },
          source_config: settings!.source_config,
        },
        setProgress,
      )
      setAnalysis(response)
      toast.success('分析完成')
    } catch (err) {
      const message = getApiErrorMessage(err)
      setError(message)
      toast.error(message)
    } finally {
      setIsAnalyzing(false)
    }
  }

  return (
    <div className="space-y-5">
      <header>
        <h1 className="text-2xl font-bold tracking-normal text-foreground md:text-3xl">快速分析</h1>
        <p className="mt-2 max-w-2xl text-sm text-muted-foreground">
          单次组合分析（不会保存历史）。完整组合管理见后续 Phase。
        </p>
      </header>

      {!aiConfigured && (
        <div className="rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-800">
          尚未配置 AI。请前往 <Link to="/settings" className="font-medium underline">/settings</Link>。
        </div>
      )}

      <div className="grid grid-cols-1 gap-5 lg:grid-cols-[360px_minmax(0,1fr)]">
        <HoldingsEditor
          holdings={holdings}
          error={error}
          isAnalyzing={isAnalyzing}
          onChange={setHoldings}
          onAnalyze={handleAnalyze}
        />
        <div className="space-y-5">
          {analysis ? <SummaryCard analysis={analysis} /> : null}
          {analysis ? <SourceResultsPanel sourceResults={analysis.source_results} /> : null}
          <ReportPanel report={analysis?.report ?? ''} isAnalyzing={isAnalyzing} progress={progress} />
        </div>
      </div>
    </div>
  )
}
