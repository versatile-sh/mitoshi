import { useState, type ReactNode } from 'react'
import { shortSha } from '../../lib/format'
import { Button, Field, Icon, Menu, MenuItem, Picker, Popover, Textarea, Tip } from '../../ui'
import { rollupSummary } from '../prs/derive'
import type { PrSummary } from '../prs/types'
import { ActionDialog } from './ActionDialog'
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

type Asked = Pick<PrButtonsProps, 'pr' | 'gate' | 'methods' | 'canMerge'>

const blocksOf = ({ pr, gate, methods, canMerge = true }: Asked) => {
  if (gate.mode === 'locked') return { approve: gate.reason, merge: gate.reason }
  if (!canMerge)
    return {
      approve: approveBlock(pr),
      merge: 'Merging needs the maintain or admin permission on this repository.',
    }
  return {
    approve: approveBlock(pr),
    merge: mergeBlock(pr) ?? (methods.length === 0 ? 'The repository allows no merge method.' : null),
  }
}

/** The pull request buttons: Approve and Merge with its methods; hidden when the feature is off, disabled with a reason when the role, the draft state or failing checks forbid it. */
export const PrButtons = ({
  pr,
  gate,
  methods,
  canApprove = true,
  canMerge = true,
  onApprove,
  onMerge,
}: PrButtonsProps) => {
  if (gate.mode === 'hidden') return null
  const why = blocksOf({ pr, gate, methods, canMerge })
  const approve = (
    <Button icon="check" disabled={why.approve !== null} onClick={onApprove}>
      Approve
    </Button>
  )
  const merge =
    why.merge === null ? (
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
      {!canApprove ? null : why.approve === null ? approve : <Tip tip={why.approve}>{approve}</Tip>}
      {why.merge === null ? merge : <Tip tip={why.merge}>{merge}</Tip>}
    </span>
  )
}

type MoreItems = ((close: () => void) => ReactNode) | undefined

export type PrMenuItemsProps = PrButtonsProps & {
  href: string | undefined
  close: () => void
  more?: MoreItems
}

/** The same actions as one menu, for a phone, where buttons would take the room of the tabs: what is not allowed is greyed out, and the reason stands under the list, because a finger opens no tooltip. */
export const PrMenuItems = ({ href, close, more, ...asked }: PrMenuItemsProps) => {
  const { methods, canApprove = true, onApprove, onMerge } = asked
  const why = blocksOf(asked)
  const reasons = [canApprove ? why.approve : null, why.merge].filter((reason) => reason !== null)
  return (
    <div className="gh-menu">
      <Menu label="Pull request actions">
        {canApprove ? (
          <MenuItem
            icon="check"
            disabled={why.approve !== null}
            onSelect={() => {
              close()
              onApprove()
            }}
          >
            Approve
          </MenuItem>
        ) : null}
        {why.merge === null ? (
          methods.map((m) => (
            <MenuItem
              key={m}
              icon="merge"
              onSelect={() => {
                close()
                onMerge(m)
              }}
            >
              {MERGE_LABELS[m]}
            </MenuItem>
          ))
        ) : (
          <MenuItem icon="merge" disabled onSelect={close}>
            Merge
          </MenuItem>
        )}
        {href ? (
          <MenuItem icon="external" href={href} onSelect={close}>
            Open on GitHub
          </MenuItem>
        ) : null}
        {more?.(close)}
      </Menu>
      {[...new Set(reasons)].map((reason) => (
        <p key={reason} className="gh-note">
          {reason}
        </p>
      ))}
    </div>
  )
}

type PrDialog = { kind: 'approve' } | { kind: 'merge'; method: MergeMethod }

export type PrActionsProps = { pr: PrSummary; asMenu: boolean; links: ReactNode; more?: MoreItems }

/** Approve and merge for the pull request page, each behind a confirmation that names the head commit it acts on, before the `links` out of the page; `asMenu` puts all of it, with `more` for the links, behind one button. */
export const PrActions = ({ pr, asMenu, links, more }: PrActionsProps) => {
  const gh = useGitHubActions(pr.repo, true)
  const [open, setOpen] = useState<PrDialog | null>(null)
  const [comment, setComment] = useState('')
  const close = (): void => setOpen(null)
  const ask = (d: PrDialog): void => {
    gh.clear()
    setOpen(d)
  }
  const approve = async (): Promise<void> => {
    const body = { ...target, ...(comment.trim() ? { body: comment.trim() } : {}) }
    if (await gh.run('github/pr/approve', body, `Approved #${pr.number} at ${shortSha(pr.head_sha)}.`))
      setComment('')
  }
  const target = { repo: pr.repo, number: pr.number, sha: pr.head_sha }
  const caution = mergeCaution(pr)
  const method = open?.kind === 'merge' ? open.method : null
  const asked: PrButtonsProps = {
    pr,
    gate: gh.gate,
    methods: gh.caps?.merge_methods ?? [],
    canApprove: gh.caps?.approve ?? false,
    canMerge: gh.caps?.can_merge ?? false,
    onApprove: () => ask({ kind: 'approve' }),
    onMerge: (m) => ask({ kind: 'merge', method: m }),
  }
  return (
    <>
      {asMenu && gh.gate.mode !== 'hidden' ? (
        <Popover
          label="Pull request actions"
          caret={false}
          placement="end"
          triggerClassName="is-quiet"
          trigger={<Icon name="more" size={16} />}
        >
          {(shut) => <PrMenuItems {...asked} href={pr.url} close={shut} more={more} />}
        </Popover>
      ) : (
        <>
          <PrButtons {...asked} />
          {links}
        </>
      )}
      <ActionDialog
        open={open?.kind === 'approve'}
        title="Approve this pull request"
        confirm="Approve"
        busy={gh.busy}
        status={gh.status}
        onCancel={close}
        onConfirm={() => void approve()}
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
        status={gh.status}
        onCancel={close}
        onConfirm={() =>
          method
            ? void gh.run('github/pr/merge', { ...target, method }, `Merged #${pr.number} into ${pr.base}.`)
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
