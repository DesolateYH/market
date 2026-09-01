import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { useConfirm } from '@/components/ui/dialog'
import { Select } from '@/components/ui/select'
import { getApiErrorMessage } from '@/lib/api'
import { assistantApply, type Proposal } from '@/lib/assistant-api'
import { getPortfolio, listPortfolios } from '@/lib/portfolio-api'
import { AlertPatchFields } from './AlertPatchFields'
import { HoldingsProposalFields } from './HoldingsProposalFields'
import { SimpleProposalFields } from './SimpleProposalFields'
import { TradeProposalFields } from './TradeProposalFields'
import { FormError } from '@/components/ui/form-error'

const KIND_LABEL: Record<Proposal['kind'], string> = {
  add_trade: '记一笔流水',
  patch_holdings: '改持仓里的数',
  watchlist_add: '加进观察名单',
  create_alert: '建一条告警规则',
  patch_alert: '改一条已有的告警',
  import_holdings: '从截图导入持仓',
}

/** Which kinds are meaningless without a book. A watchlist is account-wide. */
function needsBook(kind: Proposal['kind']): boolean {
  return kind === 'add_trade' || kind === 'patch_holdings'
}

// The same keys the corresponding forms invalidate. The assistant writes through
// those services, so it has to refresh the same screens.
const INVALIDATED = [['portfolio'], ['portfolios'], ['overview'], ['trades'], ['alerts']]

/**
 * One proposal, editable, with a single confirm.
 *
 * Inline rather than a modal: the conversation has to stay scrollable, and a card
 * that has already been applied should still be readable afterwards.
 */
export function ProposalCard({
  proposal,
  onApplied,
}: {
  proposal: Proposal
  onApplied?: (message: string) => void
}) {
  const [draft, setDraft] = useState<Proposal>(proposal)
  const [problems, setProblems] = useState<string[]>(proposal.problems ?? [])
  const [done, setDone] = useState('')
  const [error, setError] = useState('')
  const queryClient = useQueryClient()
  const { confirm, confirmDialog } = useConfirm()

  // Asked once, from the proposal as it arrived: the picker must not vanish the
  // moment a book is chosen, or there is no way to change the answer.
  const mustAsk = needsBook(proposal.kind) && !proposal.portfolio_id

  const books = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios, enabled: mustAsk })
  const book = useQuery({
    queryKey: ['portfolio', draft.portfolio_id],
    queryFn: () => getPortfolio(draft.portfolio_id ?? ''),
    enabled: draft.kind === 'patch_holdings' && !!draft.portfolio_id,
  })

  // An edit answers whatever problem described the old value, so it stops blocking
  // the button. Apply revalidates, which is where a bad edit gets caught — guessing
  // at it here would mean reimplementing the domain rules in the browser.
  const edit = (next: Proposal) => {
    setDraft(next)
    setProblems([])
    setError('')
  }

  const apply = useMutation({
    mutationFn: () => assistantApply(draft),
    onSuccess: (result) => {
      if (result.problems?.length) {
        // A 200 with problems means nothing was written. Showing it as success would
        // be the worst possible lie for a write.
        setProblems(result.problems)
        return
      }
      const message = result.applied ?? '已写入'
      setDone(message)
      for (const queryKey of INVALIDATED) void queryClient.invalidateQueries({ queryKey })
      onApplied?.(message)
    },
    onError: (err) => setError(getApiErrorMessage(err)),
  })

  const blocked =
    apply.isPending || problems.length > 0 || (needsBook(draft.kind) && !draft.portfolio_id)

  // Rows the draft would delete. Editing a figure is recoverable — the old value is
  // still on screen — but a dropped row is gone, so it gets the same second question
  // the trades table asks before deleting one.
  const removals = draft.holdings?.patches.filter((patch) => patch.remove).map((patch) => patch.code) ?? []

  const requestApply = async () => {
    if (removals.length > 0) {
      const agreed = await confirm({
        title: `确认删掉 ${removals.join('、')} 这 ${removals.length} 行？`,
        description: '删掉的持仓行不能撤销。历史流水不受影响。',
        confirmLabel: '删掉',
        destructive: true,
      })
      if (!agreed) return
    }
    apply.mutate()
  }

  return (
    <div className="space-y-3 rounded-lg border border-border bg-muted/30 p-3">
      <div>
        <p className="text-xs font-medium text-muted-foreground">{KIND_LABEL[draft.kind]}</p>
        {/* Always on the card: this is what makes a misread visible before it is a
            wrong write, and it costs one glance. */}
        <p className="text-sm font-medium text-foreground">{draft.summary}</p>
      </div>

      {draft.kind === 'add_trade' && draft.trade ? (
        <TradeProposalFields trade={draft.trade} onChange={(trade) => edit({ ...draft, trade })} />
      ) : null}
      {draft.kind === 'patch_holdings' && draft.holdings ? (
        <HoldingsProposalFields
          holdings={draft.holdings}
          current={book.data?.holdings}
          onChange={(holdings) => edit({ ...draft, holdings })}
        />
      ) : null}
      {draft.kind === 'patch_alert' && draft.alert_patch ? (
        <AlertPatchFields
          patch={draft.alert_patch}
          onChange={(alert_patch) => edit({ ...draft, alert_patch })}
        />
      ) : null}
      {draft.kind === 'watchlist_add' || draft.kind === 'create_alert' || draft.kind === 'import_holdings' ? (
        <SimpleProposalFields proposal={draft} onChange={edit} />
      ) : null}

      {mustAsk && (
        <label className="block text-xs text-muted-foreground">
          加进哪个组合
          <Select
            aria-label="加进哪个组合"
            className="mt-1"
            size="sm"
            value={draft.portfolio_id ?? ''}
            onChange={(event) => edit({ ...draft, portfolio_id: event.target.value })}
          >
            <option value="">请选择</option>
            {/* An archived book is out of every holdings figure the app shows, so
                writing into one is exactly the mistake the dashboard warns about. */}
            {(books.data ?? [])
              .filter((candidate) => !candidate.archived_at)
              .map((candidate) => (
                <option key={candidate.id} value={candidate.id}>{candidate.name}</option>
              ))}
          </Select>
        </label>
      )}

      {problems.length > 0 && (
        <ul role="status" className="space-y-1 rounded-md border border-destructive/30 bg-destructive/5 p-2">
          {problems.map((problem) => (
            <li key={problem} className="text-xs text-destructive">{problem}</li>
          ))}
        </ul>
      )}
      {/* Amber and outside `blocked`: a duplicate is worth seeing before confirming
          and is never a reason to refuse. Read from the proposal as it arrived, not
          the draft — an edit answers a problem but says nothing about the ledger. */}
      {(proposal.warnings?.length ?? 0) > 0 && (
        <ul
          role="status"
          className="space-y-1 rounded-md border border-amber-300 bg-amber-50 p-2 dark:border-amber-500/40 dark:bg-amber-950/40"
        >
          {proposal.warnings?.map((warning) => (
            <li key={warning} className="text-xs text-amber-800 dark:text-amber-200">{warning}</li>
          ))}
        </ul>
      )}
      <FormError error={error} className="text-xs" />

      {/* An import has no confirm: the deep link is its confirmation face, and a
          button here would be a second write path to the same thing. */}
      {draft.kind === 'import_holdings' ? null : done ? (
        <p className="text-xs font-medium text-emerald-600 dark:text-emerald-400">{done}</p>
      ) : (
        <Button type="button" size="sm" disabled={blocked} onClick={() => void requestApply()}>
          {apply.isPending ? '写入中…' : '确认'}
        </Button>
      )}
      {confirmDialog}
    </div>
  )
}
