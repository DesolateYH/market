export const APP_NAME = 'AI 基金分析'

type TitledMatch = { handle?: unknown }

/**
 * Browser-tab title for the matched route chain: the deepest route that
 * declares `handle.title`, wins, so a child overrides its parent.
 */
export function formatPageTitle(matches: TitledMatch[]): string {
  for (let i = matches.length - 1; i >= 0; i--) {
    const handle = matches[i]?.handle as { title?: unknown } | undefined
    const title = handle?.title
    if (typeof title === 'string' && title.trim() !== '') {
      return `${title} · ${APP_NAME}`
    }
  }
  return APP_NAME
}
