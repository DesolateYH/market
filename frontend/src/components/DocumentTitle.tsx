import { useEffect } from 'react'
import { useMatches } from 'react-router-dom'
import { formatPageTitle } from '@/lib/page-title'

/**
 * Keeps the browser tab named after the page. Without it every tab reads
 * "AI 基金分析", which is useless once a couple of them are open side by side.
 */
export function DocumentTitle() {
  const matches = useMatches()
  const title = formatPageTitle(matches)
  useEffect(() => {
    document.title = title
  }, [title])
  return null
}
