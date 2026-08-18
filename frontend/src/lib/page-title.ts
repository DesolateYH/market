export const APP_NAME = 'AI 基金分析'

type TitledMatch = { handle?: unknown }

/**
 * The page's own name: the deepest matched route that declares `handle.title`,
 * so a child overrides its parent. null when no route in the chain names itself.
 *
 * Shared by the browser tab and the header breadcrumb — two places showing the
 * name of the same page, which must not be able to disagree about which route
 * supplies it.
 */
export function pageTitleFrom(matches: TitledMatch[]): string | null {
  for (let i = matches.length - 1; i >= 0; i--) {
    const handle = matches[i]?.handle as { title?: unknown } | undefined
    const title = handle?.title
    if (typeof title === 'string' && title.trim() !== '') {
      return title
    }
  }
  return null
}

/** Browser-tab title for the matched route chain. */
export function formatPageTitle(matches: TitledMatch[]): string {
  const title = pageTitleFrom(matches)
  return title ? `${title} · ${APP_NAME}` : APP_NAME
}
