import { useState } from 'react'
import { Settings, TrendingUp } from 'lucide-react'

import { ConfigPanel } from './components/ConfigPanel'
import { HoldingsEditor } from './components/HoldingsEditor'
import { ReportPanel } from './components/ReportPanel'
import { SummaryCard } from './components/SummaryCard'
import { analyzePortfolio, getApiErrorMessage } from './lib/api'
import { loadSavedConfig, saveConfig as persistConfig } from './lib/config'
import { parseHoldingDrafts } from './lib/holdings'
import type { HoldingDraft, PortfolioAnalysis } from './types'

function App() {
  const [savedConfig] = useState(() => loadSavedConfig(localStorage))
  const [config, setConfig] = useState(savedConfig.config)
  const [holdings, setHoldings] = useState<HoldingDraft[]>([{ code: '', amount: '' }])
  const [isAnalyzing, setIsAnalyzing] = useState(false)
  const [analysis, setAnalysis] = useState<PortfolioAnalysis | null>(null)
  const [error, setError] = useState('')
  const [showSettings, setShowSettings] = useState(!savedConfig.hasSavedConfig)

  const saveConfig = () => {
    persistConfig(localStorage, config)
    setShowSettings(false)
  }

  const handleAnalyze = async () => {
    if (!config.api_key.trim()) {
      setError('请先配置 API Key')
      setShowSettings(true)
      return
    }

    const parsedHoldings = parseHoldingDrafts(holdings)
    if (parsedHoldings.error) {
      setError(parsedHoldings.error)
      return
    }

    setIsAnalyzing(true)
    setError('')
    setAnalysis(null)

    try {
      const response = await analyzePortfolio({
        holdings: parsedHoldings.holdings,
        ai_config: config,
      })
      setAnalysis(response)
    } catch (err) {
      setError(getApiErrorMessage(err))
    } finally {
      setIsAnalyzing(false)
    }
  }

  return (
    <div className="min-h-screen bg-slate-50 px-4 py-6 text-slate-900 md:px-8">
      <div className="mx-auto max-w-6xl space-y-5">
        <header className="flex flex-col gap-4 md:flex-row md:items-center md:justify-between">
          <div>
            <h1 className="flex items-center gap-2 text-2xl font-bold tracking-normal text-slate-950 md:text-3xl">
              <TrendingUp className="text-indigo-600" />
              AI 基金智能分析系统
            </h1>
            <p className="mt-2 max-w-2xl text-sm text-slate-500">
              面向单用户的组合分析工作台，行情与 AI 输出仅供研究参考，不构成投资建议。
            </p>
          </div>
          <button
            type="button"
            onClick={() => setShowSettings((value) => !value)}
            className="inline-flex h-10 w-10 items-center justify-center rounded-md border border-slate-300 bg-white text-slate-700 shadow-sm hover:bg-slate-50"
            aria-label="切换配置面板"
          >
            <Settings size={18} />
          </button>
        </header>

        {showSettings && (
          <ConfigPanel config={config} onChange={setConfig} onSave={saveConfig} />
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
            <ReportPanel report={analysis?.report ?? ''} isAnalyzing={isAnalyzing} />
          </div>
        </div>
      </div>
    </div>
  )
}

export default App
