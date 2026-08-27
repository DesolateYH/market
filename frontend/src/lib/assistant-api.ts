import { createClient } from './http'
import { streamPostJSON } from './stream-post'
import type { AlertMetric, AlertSeverity, Comparator } from './alert-api'
import type { ChatMessage } from './assistant-history'

// A turn is at least two model calls, so it needs more room than the default.
// 300s, matching nginx's proxy_read_timeout. It was 120, which is inside the
// range one ACP answer legitimately takes — every call spawns an agent process,
// hands it the handshake and sets the model before the model sees anything — so
// a normal slow answer and a hang were the same event on screen. Now that the
// reader can press 停止, when to give up is theirs to decide; the timeout is only
// there so a request cannot outlive the proxy in front of it.
const client = createClient(300_000)

export type ProposalKind =
  | 'add_trade'
  | 'patch_holdings'
  | 'watchlist_add'
  | 'create_alert'
  | 'patch_alert'
  | 'import_holdings'

export type TradeProposal = {
  code: string
  name?: string
  side: 'buy' | 'sell' | 'dividend'
  trade_date: string
  amount: number
  /** Absent means the share count was not recorded — which is not the same as zero. */
  shares?: number
  fee?: number
  note?: string
}

export type HoldingPatch = {
  code: string
  remove?: boolean
  /** Opens a new row for a code the book does not hold yet. Never inferred from
   *  "this code is absent": a mistyped code would become a position instead of an
   *  error. */
  add?: boolean
  /** Absent means leave it alone; 0 means change it to zero. */
  amount?: number
  cost_amount?: number
  /** Only meaningful on an added row — an existing row keeps its resolved name. */
  name?: string
}

export type HoldingsProposal = { patches: HoldingPatch[]; cash_amount?: number }

export type WatchlistProposal = {
  watchlist_id?: string
  name: string
  items: { code: string; note?: string }[]
}

/**
 * Every field domain.AlertRule carries at the proposal boundary, not just the ones
 * the card renders. The proposal is echoed back to apply, so a field named here and
 * dropped there would arrive at ValidateAlertRule as a zero — a cooldown the
 * extractor set would silently become 0 minutes.
 */
export type AlertRuleDraft = {
  name: string
  metric: AlertMetric
  comparator: Comparator
  threshold: number
  code?: string
  severity: AlertSeverity
  enabled: boolean
  portfolio_id?: string
  channels?: string[]
  cooldown_minutes?: number
  /** "HH:MM"; both absent = no quiet window. */
  quiet_from?: string
  quiet_to?: string
}

export type AlertProposal = { rule: AlertRuleDraft }

/**
 * A change to a rule that already exists.
 *
 * Two fields only — the switch and the threshold — because those are what anyone
 * says in a sentence. `before_*` is filled by the server so the card can show
 * before/after without a second lookup; absent means the rule could not be read,
 * not that it is off or at zero.
 */
export type AlertPatchProposal = {
  rule_id: string
  rule_name?: string
  enabled?: boolean
  threshold?: number
  before_enabled?: boolean
  before_threshold?: number
}

/** `warnings` is the import preview's own segmented report, passed through verbatim. */
export type ImportProposal = { import_id: string; recognized: number; warnings?: string[] }

/**
 * One write the assistant is asking permission for.
 *
 * Editable before confirming, and echoed back to apply — which revalidates, so a
 * corrected figure is honoured and a bad edit is caught server-side.
 */
export type Proposal = {
  kind: ProposalKind
  summary: string
  /** Empty means the server could not tell which book; the card must ask. */
  portfolio_id?: string
  trade?: TradeProposal
  holdings?: HoldingsProposal
  watchlist?: WatchlistProposal
  alert?: AlertProposal
  alert_patch?: AlertPatchProposal
  import?: ImportProposal
  /** Why this cannot be applied yet, in the domain's own words. */
  problems?: string[]
  /**
   * Worth knowing before confirming, but not a reason to refuse — must never
   * disable the button. Two buys of the same amount on the same day are legitimate.
   */
  warnings?: string[]
}

export type AssistantTurnResult = {
  reply: string
  proposals: Proposal[]
  /** Set when the turn started a recognition task; subscribe to the task centre. */
  task_id?: string
  /** Where the recognition's preview will be readable once task_id succeeds. */
  import_id?: string
}

export type AssistantApplyResult = { applied?: string; problems?: string[] }

/**
 * One chat turn.
 *
 * With `onDelta` the reply streams back over `fetch`, so the reader watches it
 * being written instead of waiting for the whole thing; without it the request
 * stays on axios. Only the two question intents produce prose — a proposal turn
 * comes back as cards and simply never calls onDelta.
 */
export async function assistantTurn(body: {
  message: string
  portfolio_id?: string
  history: ChatMessage[]
}, signal?: AbortSignal, onDelta?: (text: string) => void): Promise<AssistantTurnResult> {
  if (onDelta) {
    return streamPostJSON<AssistantTurnResult>('/assistant/turn', body, { signal, onDelta })
  }
  return (await client.post<AssistantTurnResult>('/assistant/turn', body, { signal })).data
}

export async function assistantApply(proposal: Proposal): Promise<AssistantApplyResult> {
  return (await client.post<AssistantApplyResult>('/assistant/apply', { proposal })).data
}

/**
 * The same turn, with a picture.
 *
 * multipart rather than a base64 field: an 8MB screenshot inflates by a third in
 * base64, and the server already has one multipart image reader with the size limit
 * and the format check in it.
 */
export async function assistantTurnWithImage(body: {
  message: string
  portfolio_id?: string
  /** Set to 'add_trade' when the user presses 「这是交易记录」. */
  intent?: string
  history: ChatMessage[]
  image: File
}, signal?: AbortSignal): Promise<AssistantTurnResult> {
  const form = new FormData()
  form.append('image', body.image)
  form.append('message', body.message)
  if (body.portfolio_id) form.append('portfolio_id', body.portfolio_id)
  if (body.intent) form.append('intent', body.intent)
  form.append('history', JSON.stringify(body.history))
  // No Content-Type header on purpose: the browser has to set the boundary.
  return (await client.post<AssistantTurnResult>('/assistant/turn', form, { signal })).data
}
