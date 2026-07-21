import { toast } from 'sonner'

export async function copyReportMarkdown(report: string) {
  try {
    await navigator.clipboard.writeText(report)
    toast.success('已复制报告 Markdown')
  } catch {
    toast.error('复制失败，请手动选择内容复制')
  }
}

export function downloadReportMarkdown(report: string, filenamePrefix = '分析报告') {
  const blob = new Blob([report], { type: 'text/markdown;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `${filenamePrefix}-${new Date().toISOString().slice(0, 10)}.md`
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}
