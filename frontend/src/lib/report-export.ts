import { toast } from 'sonner'

import { AI_DISCLAIMER, DISCLAIMER_MARKER } from './ai-disclaimer'

/**
 * reportForExport is the report as it should leave the app.
 *
 * On screen the disclaimer is a separate element under the report; in a copied
 * or downloaded file there is no such element, so it has to be part of the text.
 * Reports written while the prompts still asked for one keep theirs.
 */
export function reportForExport(report: string): string {
  if (!report.trim() || report.includes(DISCLAIMER_MARKER)) return report
  return `${report.trimEnd()}\n\n---\n\n${AI_DISCLAIMER}\n`
}

export async function copyReportMarkdown(report: string) {
  try {
    await navigator.clipboard.writeText(reportForExport(report))
    toast.success('已复制报告 Markdown')
  } catch {
    toast.error('复制失败，请手动选择内容复制')
  }
}

export function downloadReportMarkdown(report: string, filenamePrefix = '分析报告') {
  const blob = new Blob([reportForExport(report)], { type: 'text/markdown;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `${filenamePrefix}-${new Date().toISOString().slice(0, 10)}.md`
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}
