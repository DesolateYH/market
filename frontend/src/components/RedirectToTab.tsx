import { Navigate, useParams } from 'react-router-dom'

/** Redirects a legacy portfolio sub-route to the tabbed workbench. */
export function RedirectToTab({ tab }: { tab: string }) {
  const { id } = useParams()
  return <Navigate to={`/portfolios/${id}?tab=${tab}`} replace />
}
