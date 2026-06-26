import { useQuery } from '@tanstack/react-query'
import { Cpu } from 'lucide-react'
import { getMyAIModel } from '@/lib/me-api'

// 只读徽章：显示当前用户生效的模型；所有用户可见。
export function ModelBadge() {
  const { data } = useQuery({ queryKey: ['me-ai-model'], queryFn: getMyAIModel, staleTime: 60_000 })
  if (!data) return null
  return (
    <div
      className="flex items-center gap-1.5 px-3 py-2 text-xs text-muted-foreground"
      title={`Provider: ${data.provider}`}
    >
      <Cpu className="h-3.5 w-3.5 shrink-0" />
      <span className="truncate">模型：{data.model_label}</span>
    </div>
  )
}
