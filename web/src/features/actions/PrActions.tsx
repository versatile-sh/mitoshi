import { useState } from 'react'
import { shortSha } from '../../lib/format'
import { Button, Field, Picker, Textarea, Tip } from '../../ui'
import { rollupSummary } from '../prs/derive'
import type { PrSummary } from '../prs/types'
import { ActionDialog, ActionNote } from './ActionDialog'
import { approveBlock, MERGE_LABELS, mergeBlock, mergeCaution, type Gate } from './derive'
import type { MergeMethod } from './types'
import { useGitHubActions } from './useGitHubActions'
import './actions.css'

export type PrButtonsProps = {
  pr: Pick<PrSummary, 'state' | 'draft' | 'checks'>
  gate: Gate
  methods: MergeMethod[]
  canApprove?: boolean
  canMerge?: boolean
  onApprove: () => void
  onMerge: (m: MergeMethod) => void
}

const isMethod = (v: string, methods: MergeMethod[]): v is MergeMethod => methods.some((m) => m === v)

/** The pull request buttons: Approve and Merge with its methods; hidden when the feature is off, disabled with a reason when the role, the draft state or failing checks forbid it. */
export const PrButtons = ({ pr, gate, methods, canApprove = true, canMerge = true, onApprove, onMerge }: PrButtonsProps) => {
  if (gate.mode === 'hidden') return null
  const locked = gate.mode === 'locked'
  const approveWhy = locked ? gate.reason : approveBlock(pr)
  const mergeWhy = locked
    ? gate.reason
    : !canMerge
      ? 'Merging needs the maintain or admin permission on this repository.'
      : (mergeBlock(pr) ?? (methods.length === 0 ? 'The repository allows no merge method.' : null))
  const approve = (
    <Button icon="check" disabled={approveWhy !== null} onClick={onApprove}>
      Approve
    </Button>
  )
  const merge =
    mergeWhy === null ? (
      <Picker
        label="Merge this pull request"
        trigger="Merge"
        caret
        options={methods.map((m) => ({ value: m, text: MERGE_LABELS[m] }))}
        onSelect={(v) => {
          if (isMethod(v, methods)) onMerge(v)
        }}
      />
    ) : (
      <Button icon="merge" disabled>
        Merge
      </Button>
    )
  return (
    <span className="gh-actions gh-actions-pr" role="group" aria-label="GitHub actions">
      {!canApprove ? null : approveWhy === null ? approve : <Tip tip={approveWhy}>{approve}</Tip>}
      {mergeWhy === null ? merge : <Tip tip={mergeWhy}>{merge}</Tip>}
    </span>
  )
}

type PrDialog = { kind: 'approve' } | { kind: 'merge'; method: MergeMethod }

/** Approve and merge for the pull request page, each behind a confirmation that names the head commit it acts on. */
export const PrActions = ({ pr }: { pr: PrSummary }) => {
  const gh = useGitHubActions(pr.repo, true)
  const [open, setOpen] = useState<PrDialog | null>(null)
  const [comment, setComment] = useState('')
  const close = (): void => setOpen(null)
  const ask = (d: PrDialog): void => {
    gh.clear()
    setOpen(d)
  }
  const send = async (path: 'github/pr/approve' | 'github/pr/merge', body: Record<string, unknown>, done: string): Promise<void> => {
    if (await gh.run(path, body, done)) close()
  }
  const target = { repo: pr.repo, number: pr.number, sha: pr.head_sha }
  const error = gh.status?.kind === 'error' ? gh.status.message : null
  const caution = mergeCaution(pr)
  const method = open?.kind === 'merge' ? open.method : null
  return (
    <>
      <PrButtons
        pr={pr}
        gate={gh.gate}
        methods={gh.caps?.merge_methods ?? []}
        canApprove={gh.caps?.approve ?? false}
        canMerge={gh.caps?.can_merge ?? false}
        onApprove={() => ask({ kind: 'approve' })}
        onMerge={(m) => ask({ kind: 'merge', method: m })}
      />
      <ActionNote status={open ? null : gh.status} onDismiss={gh.clear} />
      <ActionDialog
        open={open?.kind === 'approve'}
        title="Approve this pull request"
        confirm="Approve"
        busy={gh.busy}
        error={error}
        onCancel={close}
        onConfirm={() =>
          void send(
            'github/pr/approve',
            { ...target, ...(comment.trim() ? { body: comment.trim() } : {}) },
            `Approved #${pr.number} at ${shortSha(pr.head_sha)}.`,
          )
        }
      >
        <p>
          Approve #{pr.number} at commit <span className="mono">{shortSha(pr.head_sha)}</span>. If the branch
          moves, the approval stays on this commit. It is recorded in the audit log.
        </p>
        <Field label="Comment" hint="Optional.">
          <Textarea rows={3} value={comment} maxLength={4000} onChange={(e) => setComment(e.target.value)} />
        </Field>
      </ActionDialog>
      <ActionDialog
        open={method !== null}
        title="Merge this pull request"
        confirm={method ? MERGE_LABELS[method] : 'Merge'}
        busy={gh.busy}
        error={error}
        onCancel={close}
        onConfirm={() =>
          method
            ? void send('github/pr/merge', { ...target, method }, `Merged #${pr.number} into ${pr.base}.`)
            : undefined
        }
      >
        <p>
          {method ? MERGE_LABELS[method] : 'Merge'}: <span className="mono">{pr.branch}</span> into{' '}
          <span className="mono">{pr.base}</span>.
        </p>
        <dl className="gh-facts">
          <dt>Head commit</dt>
          <dd className="mono">{shortSha(pr.head_sha)}</dd>
          <dt>Checks</dt>
          <dd>{rollupSummary(pr.checks)}</dd>
        </dl>
        {caution ? <p className="muted">{caution}</p> : null}
        <p className="muted">
          GitHub merges only while the head is still this commit, and branch protection and required reviews
          always apply. It is recorded in the audit log.
        </p>
      </ActionDialog>
    </>
  )
}
