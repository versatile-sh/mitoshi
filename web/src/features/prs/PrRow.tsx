import { memo } from 'react'
import { href } from '../../app/route'
import { relative } from '../../lib/format'
import { Badge, Chip, ClipLink, Icon, Moment, RepoName, RollupBar, Td, Tooltip, type Tone } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { RepoMark } from '../fleet/RepoMark'
import { countedChecks, rollupParts, rollupSummary, rollupText } from './derive'
import { standingOf } from './needs'
import type { CheckTally, PrSummary } from './types'

/** What a row says of a pull request, in plain values: a list that comes in again draws only the rows that say something new. */
export type PrRowProps = Pick<PrSummary, 'repo' | 'number' | 'title' | 'author' | 'branch' | 'base'> &
  Omit<CheckTally, 'required_failing'> & {
    label: string
    tone: Tone
    why: string
    openedAt: string
    opened: string
    updatedAt: string
    updated: string
    showRepo: boolean
  }

/** A pull request as its row says it at an instant. */
export const rowOf = (p: PrSummary, now: number): Omit<PrRowProps, 'showRepo'> => ({
  repo: p.repo,
  number: p.number,
  title: p.title,
  author: p.author,
  branch: p.branch,
  base: p.base,
  ...standingOf(p),
  openedAt: p.created_at ?? '',
  opened: p.created_at ? relative(p.created_at, now) : '',
  updatedAt: p.updated_at,
  updated: relative(p.updated_at, now),
  total: p.checks.total,
  success: p.checks.success,
  failure: p.checks.failure,
  running: p.checks.running,
  queued: p.checks.queued,
  skipped: p.checks.skipped,
  cancelled: p.checks.cancelled,
})

const Branches = ({ from, into }: { from: string; into: string }) => (
  <Tooltip title={`${from} → ${into}`} whenCut>
    {({ onPointerEnter, onPointerLeave, 'data-tip': tip }) => (
      <span
        className="pr-branches"
        data-tip={tip}
        onPointerEnter={onPointerEnter}
        onPointerLeave={onPointerLeave}
      >
        <Chip icon="branch">{from}</Chip>
        <Icon name="arrow-right" size={12} label="into" />
        <span className="mono">{into}</span>
      </span>
    )}
  </Tooltip>
)

const Checks = ({ checks }: { checks: Omit<CheckTally, 'required_failing'> }) => {
  const tally = { ...checks, required_failing: [] }
  if (countedChecks(tally) === 0)
    return <span className="muted">{checks.total === 0 ? 'None' : 'All skipped'}</span>
  return (
    <>
      <RollupBar segments={rollupParts(tally)} label={rollupSummary(tally)} />
      <span className="mono">{rollupText(tally)}</span>
    </>
  )
}

/** One pull request in a list: what it changes and who wants it, how it stands and why, and how its checks went. */
export const PrRow = memo(({ showRepo, ...p }: PrRowProps) => (
  <tr>
    <Td className="col-pr col-main">
      <div className="row-text">
        <ClipLink
          className="row-title row-link"
          tip={p.title}
          to={href({ name: 'pr', repo: p.repo, number: p.number })}
        >
          {p.title}
        </ClipLink>
        <span className="row-meta">
          <span className="mono">#{p.number}</span>
          <span className="pr-author truncate">{p.author}</span>
          <Branches from={p.branch} into={p.base} />
        </span>
      </div>
    </Td>
    {showRepo ? (
      <Td label="Repository" className="col-repo">
        <span className="dt-name">
          <RepoMark repo={p.repo} size="sm" />
          <ClipLink className="goes" to={href({ name: 'repo', repo: p.repo, tab: 'prs' })} tip={p.repo}>
            <RepoName repo={p.repo} />
          </ClipLink>
        </span>
      </Td>
    ) : null}
    <Td label="State" className="col-stands">
      <Badge tone={p.tone}>{p.label}</Badge>
      {p.why ? (
        <ClipText className="pr-why" tabbable={false}>
          {p.why}
        </ClipText>
      ) : null}
    </Td>
    <Td label="Checks" className="col-checks">
      <Checks checks={p} />
    </Td>
    <Td label="Opened" className={p.opened ? 'col-num col-opened mono muted' : 'col-num is-none muted'}>
      {p.opened ? <Moment at={p.openedAt}>{p.opened}</Moment> : '–'}
    </Td>
    <Td label="Updated" className="col-num mono muted">
      <Moment at={p.updatedAt}>{p.updated}</Moment>
    </Td>
  </tr>
))
PrRow.displayName = 'PrRow'
