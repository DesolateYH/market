import { createClient } from './http'

const client = createClient(30_000)

export type DashNotification = { id: string; title: string; severity: string; created_at: string }
export type DashAlertEvent = {
  id: string
  message: string
  severity: string
  fired_at: string
  /** The rule this came from. Both absent for events written before they were stored. */
  rule_id?: string
  rule_name?: string
}
export type DashJob = {
  id: string
  name: string
  cron_expr: string
  next_run_at?: string
  /** How the last finished run went; absent when the job has never run. */
  last_run_status?: string
  /** Consecutive runs ending in that status. Capped server-side. */
  last_run_streak?: number
}
export type DashReport = { id: string; status: string; output_format: string; generated_at: string }

export type Overview = {
  /** Live books only — archived ones are counted in archived_count instead. */
  portfolio_count: number
  /**
   * Books left out of every holdings figure below, because a retired book is not
   * what the account holds now. Absent when there are none.
   *
   * Realized P&L deliberately still includes them: money banked in a book you
   * later retired is still money you banked.
   */
  archived_count?: number
  total_invested: number
  total_cash: number
  /**
   * How long ago the stalest book with positions was last edited.
   *
   * Holding amounts are market values the user typed in — nothing rewrites them
   * from a quote — so the total is exactly this fresh. Absent when nothing is held;
   * 0 means edited today.
   */
  holdings_age_days?: number
  /** The book that age was measured from, so the warning can lead to the fix. */
  stalest_book_id?: string
  stalest_book_name?: string
  /**
   * Open ledger positions no book lists.
   *
   * Recording a trade does not touch the holdings, so these are real positions
   * counting towards nothing — not the account total, not the industry mix, not a
   * single alert.
   */
  unlisted_positions?: number
  unlisted_book_id?: string
  unlisted_book_name?: string
  /** Cost basis summed over the holdings that carry one; 0 means none do. */
  total_cost?: number
  /** Gain over that same subset, so gain/cost is a real return. */
  total_gain?: number
  recent_analysis_count: number
  unread_notifications: number
  latest_notifications: DashNotification[]
  active_alert_count: number
  /**
   * Enabled rules whose book has been archived, so they cannot fire. Counted
   * apart from active_alert_count, which keeps meaning "rules switched on" — the
   * two are not meant to reconcile.
   */
  dead_alert_count?: number
  recent_alert_events: DashAlertEvent[]
  upcoming_jobs: DashJob[]
  recent_reports: DashReport[]
  asset_trend?: DashAssetPoint[]
  /** Banked profit from the ledger — separate from total_gain, which is on paper. */
  realized_pnl?: number
  /** Codes left out of realized_pnl because their cost could not be amortized. */
  realized_skipped_codes?: string[]
  /** Portfolios with any trades recorded. 0 means "no ledger", not "0 profit". */
  ledger_portfolios?: number
  /**
   * Set when the ledger could not be read. Without it, a failed read looks
   * exactly like having no trades — every ledger-derived card hides itself and
   * nothing says why.
   */
  ledger_error?: string
  /**
   * realized_pnl + total_gain — banked and on paper together. Absent, never 0,
   * whenever a half is unknown: a ledger read that failed, positions held with
   * no cost recorded, or an empty account.
   */
  total_pnl?: number
  /** Held positions total_pnl could not cover (no cost recorded), and how much money that is. */
  uncosted_codes?: string[]
  uncosted_amount?: number
  /**
   * Every fee the ledger records, and how many rows paid them. Already inside
   * realized_pnl — a buy's fee raises the cost, a sale's lowers the proceeds — so
   * the card has to say so, or a reader subtracts it twice. Guarded by
   * ledger_portfolios / ledger_error like every other ledger figure here.
   */
  fee_total?: number
  trade_count?: number
}

export type DashAssetPoint = {
  /** Shanghai trading day, "2026-03-04". */
  date: string
  value: number
  /** How many portfolios contributed that day — a jump can be a new portfolio. */
  portfolio_count: number
}

export async function getOverview(): Promise<Overview> {
  return (await client.get<Overview>('/dashboard/overview')).data
}
