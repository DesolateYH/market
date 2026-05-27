import { useState, useEffect } from 'react'
import axios from 'axios'
import ReactMarkdown from 'react-markdown'
import { PieChart, Pie, Cell, Tooltip, ResponsiveContainer } from 'recharts'
import { Loader2, Plus, Trash2, Settings, TrendingUp } from 'lucide-react'

const COLORS = ['#0088FE', '#00C49F', '#FFBB28', '#FF8042', '#8884D8', '#82CA9D']

function App() {
  const [config, setConfig] = useState({
    base_url: 'https://api.openai.com/v1',
    api_key: '',
    model_name: 'gpt-4o',
    tushare_token: ''
  })
  
  const [holdings, setHoldings] = useState([{ code: '', amount: '' }])
  const [isAnalyzing, setIsAnalyzing] = useState(false)
  const [report, setReport] = useState('')
  const [summary, setSummary] = useState(null)
  const [error, setError] = useState('')
  const [showSettings, setShowSettings] = useState(true)

  useEffect(() => {
    const savedConfig = localStorage.getItem('ai_fund_config')
    if (savedConfig) {
      setConfig(JSON.parse(savedConfig))
      setShowSettings(false)
    }
  }, [])

  const saveConfig = () => {
    localStorage.setItem('ai_fund_config', JSON.stringify(config))
    setShowSettings(false)
  }

  const addHolding = () => setHoldings([...holdings, { code: '', amount: '' }])
  const removeHolding = (idx) => setHoldings(holdings.filter((_, i) => i !== idx))
  const updateHolding = (idx, field, value) => {
    const newHoldings = [...holdings]
    newHoldings[idx][field] = value
    setHoldings(newHoldings)
  }

  const handleAnalyze = async () => {
    if (!config.api_key) {
      setError('请先配置 API Key')
      setShowSettings(true)
      return
    }

    const validHoldings = holdings
      .filter(h => h.code.trim() && h.amount)
      .map(h => ({ code: h.code, amount: parseFloat(h.amount) }))

    if (validHoldings.length === 0) {
      setError('请输入至少一个有效的持仓')
      return
    }

    setIsAnalyzing(true)
    setError('')
    setReport('')
    setSummary(null)

    try {
      const response = await axios.post('http://localhost:8000/api/analyze', {
        holdings: validHoldings,
        ai_config: config
      })
      setReport(response.data.markdown_report)
      setSummary(response.data.portfolio_summary)
    } catch (err) {
      setError(err.response?.data?.error || err.message || '分析失败')
    } finally {
      setIsAnalyzing(false)
    }
  }

  return (
    <div className="min-h-screen bg-gray-50 text-gray-900 p-4 md:p-8">
      <div className="max-w-5xl mx-auto space-y-6">
        <header className="flex items-center justify-between">
          <h1 className="text-3xl font-bold flex items-center gap-2">
            <TrendingUp className="text-blue-600" />
            AI 基金智能分析系统
          </h1>
          <button 
            onClick={() => setShowSettings(!showSettings)}
            className="p-2 bg-white rounded-full shadow hover:bg-gray-100"
          >
            <Settings />
          </button>
        </header>

        {showSettings && (
          <div className="bg-white p-6 rounded-xl shadow-sm border border-gray-100">
            <h2 className="text-xl font-semibold mb-4">系统配置</h2>
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div>
                <label className="block text-sm font-medium mb-1">API Base URL</label>
                <input 
                  type="text" 
                  className="w-full p-2 border rounded"
                  value={config.base_url}
                  onChange={e => setConfig({...config, base_url: e.target.value})}
                  placeholder="https://api.openai.com/v1"
                />
              </div>
              <div>
                <label className="block text-sm font-medium mb-1">API Key *</label>
                <input 
                  type="password" 
                  className="w-full p-2 border rounded"
                  value={config.api_key}
                  onChange={e => setConfig({...config, api_key: e.target.value})}
                />
              </div>
              <div>
                <label className="block text-sm font-medium mb-1">Model Name</label>
                <input 
                  type="text" 
                  className="w-full p-2 border rounded"
                  value={config.model_name}
                  onChange={e => setConfig({...config, model_name: e.target.value})}
                />
              </div>
              <div>
                <label className="block text-sm font-medium mb-1">TuShare Token (可选)</label>
                <input 
                  type="password" 
                  className="w-full p-2 border rounded"
                  value={config.tushare_token}
                  onChange={e => setConfig({...config, tushare_token: e.target.value})}
                  placeholder="获取A股/ETF数据需配置"
                />
              </div>
            </div>
            <button 
              onClick={saveConfig}
              className="mt-4 px-4 py-2 bg-blue-600 text-white rounded hover:bg-blue-700"
            >
              保存配置
            </button>
          </div>
        )}

        <div className="grid grid-cols-1 md:grid-cols-3 gap-6">
          <div className="md:col-span-1 bg-white p-6 rounded-xl shadow-sm border border-gray-100 h-fit">
            <h2 className="text-xl font-semibold mb-4">我的持仓</h2>
            <div className="space-y-3">
              {holdings.map((h, idx) => (
                <div key={idx} className="flex gap-2 items-center">
                  <input 
                    type="text" 
                    placeholder="代码(如005827)" 
                    className="w-1/2 p-2 border rounded text-sm"
                    value={h.code}
                    onChange={e => updateHolding(idx, 'code', e.target.value)}
                  />
                  <input 
                    type="number" 
                    placeholder="金额" 
                    className="w-1/3 p-2 border rounded text-sm"
                    value={h.amount}
                    onChange={e => updateHolding(idx, 'amount', e.target.value)}
                  />
                  <button 
                    onClick={() => removeHolding(idx)}
                    className="p-2 text-red-500 hover:bg-red-50 rounded"
                  >
                    <Trash2 size={16} />
                  </button>
                </div>
              ))}
            </div>
            <button 
              onClick={addHolding}
              className="mt-4 flex items-center gap-1 text-blue-600 text-sm hover:underline"
            >
              <Plus size={16} /> 添加资产
            </button>

            <button
              onClick={handleAnalyze}
              disabled={isAnalyzing}
              className="w-full mt-6 py-3 bg-indigo-600 text-white rounded-lg font-medium hover:bg-indigo-700 disabled:opacity-50 flex items-center justify-center gap-2"
            >
              {isAnalyzing ? <><Loader2 className="animate-spin" /> 分析中...</> : '开始智能分析'}
            </button>
            {error && <p className="mt-2 text-red-500 text-sm">{error}</p>}
          </div>

          <div className="md:col-span-2 space-y-6">
            {summary && (
              <div className="bg-white p-6 rounded-xl shadow-sm border border-gray-100 flex items-center gap-8">
                <div>
                  <p className="text-gray-500 text-sm">总持仓金额</p>
                  <p className="text-3xl font-bold">¥{summary.total_amount.toLocaleString()}</p>
                  <p className="text-gray-500 text-sm mt-1">共 {summary.holdings_count} 支资产</p>
                </div>
                <div className="h-32 flex-1">
                  <ResponsiveContainer width="100%" height="100%">
                    <PieChart>
                      <Pie
                        data={holdings.filter(h => h.code && h.amount).map(h => ({ name: h.code, value: parseFloat(h.amount) }))}
                        cx="50%"
                        cy="50%"
                        innerRadius={30}
                        outerRadius={50}
                        paddingAngle={5}
                        dataKey="value"
                      >
                        {holdings.map((_, index) => (
                          <Cell key={`cell-${index}`} fill={COLORS[index % COLORS.length]} />
                        ))}
                      </Pie>
                      <Tooltip />
                    </PieChart>
                  </ResponsiveContainer>
                </div>
              </div>
            )}

            {(report || isAnalyzing) && (
              <div className="bg-white p-6 rounded-xl shadow-sm border border-gray-100 min-h-[400px]">
                <h2 className="text-xl font-semibold mb-4 border-b pb-2">AI 分析报告</h2>
                {isAnalyzing ? (
                  <div className="flex flex-col items-center justify-center h-64 text-gray-400">
                    <Loader2 className="animate-spin mb-4" size={32} />
                    <p>正在获取实时行情并生成深度分析...</p>
                  </div>
                ) : (
                  <div className="prose prose-blue max-w-none">
                    <ReactMarkdown>{report}</ReactMarkdown>
                  </div>
                )}
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  )
}

export default App
