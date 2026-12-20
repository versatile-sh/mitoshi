import { href } from '../../app/route'
import { Badge, Icon, RollupBar, RouteLink } from '../../ui'
import { rollupParts, rollupSummary, rollupText } from './derive'
import type { CheckRollup, PrSummary } from './types'
import '../run/parts.css'

/** Pull request lifecycle state. */
export const PrStateBadge = ({ pr }: { pr: PrSummary }) => {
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

const SHOWN = 2

/** Check outcomes with an explicit unreported state. */
export const PrRollup = ({ checks }: { checks: CheckRollup }) => {
  const summary = rollupSummary(checks)
  const extra = checks.required_failing.length - SHOWN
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
        <RollupBar segments={rollupParts(checks)} label={summary} />
        <span className="mono pr-rollup-text" title={summary}>
          {rollupText(checks)} passed
        </span>
      </div>
      {checks.required_failing.length > 0 ? (
        <p className="pr-required">
          <Icon name="alert" size={12} />
          <span>
            Required failing:{' '}
            <span className="mono">{checks.required_failing.slice(0, SHOWN).join(', ')}</span>
            {extra > 0 ? ` +${extra}` : ''}
          </span>
        </p>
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
