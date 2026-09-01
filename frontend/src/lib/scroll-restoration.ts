/**
 * How a saved scroll position is filed: by page, not by history entry.
 *
 * The router's default key is `location.key`, which is a fresh value for every
 * navigation — including a `replace` that only changes a search parameter. This
 * app changes search parameters constantly without changing page: the portfolio
 * workbench puts its tab in `?tab=`, the news page its filters, the asset page
 * its window. Under the default key every one of those throws the reader back to
 * the top of a page they were already halfway down.
 *
 * Keyed on the pathname instead: arriving somewhere new starts at the top,
 * because nothing is filed under it yet; coming back to a list lands where you
 * left it; and switching a tab does not move the page.
 *
 * This matters most on a phone, which is where the app spends its life. A
 * holdings list is several screens tall there, so without any restoration at all
 * — which is what a data router does until something asks for it — tapping the
 * twenty-fifth row opens the next page already scrolled a thousand pixels down,
 * and coming back loses the reader's place in the list entirely.
 */
export function scrollRestorationKey(
  // search and hash are named so the signature says they are seen and ignored,
  // rather than merely absent.
  location: { pathname: string; search?: string; hash?: string },
): string {
  return location.pathname
}
