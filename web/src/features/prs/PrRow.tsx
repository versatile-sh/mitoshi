import { memo } from 'react'
import { href } from '../../app/route'
import { relative } from '../../lib/format'
import { Chip, ClipLink, Icon, Moment, RepoName, Td, Tooltip } from '../../ui'
import { RepoMark } from '../fleet/RepoMark'
import { PrRollup, PrStateBadge } from './PrBits'
import type { CheckTally, PrSummary } from './types'

/** What a row says of a pull request, in plain values: a list that comes in again draws only the rows that say something new. */
export type PrRowProps = Pick<
  PrSummary,
  'repo' | 'number' | 'title' | 'author' | 'branch' | 'base' | 'state' | 'draft'
> &
  Omit<CheckTally, 'required_failing'> & {
    at: string
    updated: string
    required: string
    showRepo: boolean
    showState: boolean
  }

const BETWEEN = '\n'

/** A pull request as its row says it at an instant. */
export const rowOf = (p: PrSummary, now: number): Omit<PrRowProps, 'showRepo' | 'showState'> => ({
  repo: p.repo,
  number: p.number,
  title: p.title,
  author: p.author,
  branch: p.branch,
  base: p.base,
  state: p.state,
  draft: p.draft,
  at: p.updated_at,
  updated: relative(p.updated_at, now),
  total: p.checks.total,
  success: p.checks.success,
  failure: p.checks.failure,
  running: p.checks.running,
  queued: p.checks.queued,
  skipped: p.checks.skipped,
  cancelled: p.checks.cancelled,
  required: p.checks.required_failing.join(BETWEEN),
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

/** One pull request in a list: its title, who wants to merge what into what, and how its checks went. `showState` is for a list that holds more than open ones. */
export const PrRow = memo(({ showRepo, showState, required, ...p }: PrRowProps) => (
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
          {showState || p.draft ? <PrStateBadge pr={p} /> : null}
          <span className="mono">#{p.number}</span>
          <span className="pr-author truncate">{p.author}</span>
          <Branches from={p.branch} into={p.base} />
        </span>
      </div>
    </Td>
    {showRepo ? (
      <Td label="Repository" className="col-repo">
        <span className="dt-name pr-repo">
          <RepoMark repo={p.repo} size="sm" />
          <ClipLink to={href({ name: 'repo', repo: p.repo, tab: 'prs' })} tip={p.repo}>
            <RepoName repo={p.repo} />
          </ClipLink>
        </span>
      </Td>
    ) : null}
    <Td label="Updated" className="col-num mono muted">
      <Moment at={p.at}>{p.updated}</Moment>
    </Td>
    <Td label="Checks" className="col-checks col-line">
      <PrRollup checks={{ ...p, required_failing: required ? required.split(BETWEEN) : [] }} />
    </Td>
  </tr>
))
PrRow.displayName = 'PrRow'
