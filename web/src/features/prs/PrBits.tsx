import { href } from '../../app/route'
import { Badge, Icon, RollupBar, RouteLink } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { rollupParts, rollupSummary, rollupText } from './derive'
import type { CheckTally, PrSummary } from './types'
import '../run/parts.css'

/** Pull request lifecycle state. */
export const PrStateBadge = ({ pr }: { pr: Pick<PrSummary, 'state' | 'draft'> }) => {
  if (pr.state === 'open' && pr.draft)
    return (
      <Badge tone="neutral">
        <Icon name="pr" size={12} />
        draft
      </Badge>
    )
  if (pr.state === 'merged')
    return (
      <Badge tone="info">
        <Icon name="merge" size={12} />
        merged
      </Badge>
    )
  return (
    <Badge tone={pr.state === 'open' ? 'ok' : 'neutral'}>
      <Icon name="pr" size={12} />
      {pr.state}
    </Badge>
  )
}

/** Check outcomes on one line, a bar and the passed count, with the failing required checks named on a second line that ends in an ellipsis. */
export const PrRollup = ({ checks }: { checks: CheckTally }) => {
  const summary = rollupSummary(checks)
  const failing = checks.required_failing
  if (checks.total === 0)
    return (
      <span className="pr-no-checks">
        <Icon name="clock" size={14} />
        No checks reported
      </span>
    )
  return (
    <div className="pr-rollup">
      <div className="pr-rollup-line">
        <span className="pr-rollup-bar">
          <RollupBar segments={rollupParts(checks)} label={summary} />
        </span>
        <span className="mono pr-rollup-text">{rollupText(checks)} passed</span>
      </div>
      {failing.length > 0 ? (
        <span className="pr-required">
          <Icon name="alert" size={12} />
          <ClipText tip={`Required checks failing: ${failing.join(', ')}`} tabbable={false}>
            {`${failing.length} required failing: ${failing.join(', ')}`}
          </ClipText>
        </span>
      ) : null}
    </div>
  )
}

/** Compact pull requests and their latest check outcomes. */
export const PrCompactList = ({ prs }: { prs: PrSummary[] }) => (
  <ul className="pr-compact">
    {prs.map((p) => (
      <li key={`${p.repo}#${p.number}`} className="pr-compact-row">
        <div className="row-text">
          <RouteLink className="row-title row-link" to={href({ name: 'pr', repo: p.repo, number: p.number })}>
            {p.title}
          </RouteLink>
          <span className="row-meta">
            <PrStateBadge pr={p} />
            <span className="mono">#{p.number}</span>
            <span>{p.author}</span>
          </span>
        </div>
        <PrRollup checks={p.checks} />
      </li>
    ))}
  </ul>
)
