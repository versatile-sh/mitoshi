import type { MouseEvent, ReactNode } from 'react'
import { useAppDispatch } from '../../app/hooks'
import { href } from '../../app/route'
import { selectJob } from '../../app/uiSlice'
import { Badge, Icon, RollupBar } from '../../ui'
import { rollupParts, rollupSummary, rollupText } from './derive'
import type { CheckRollup, PrSummary } from './types'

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

export const PrRollup = ({ checks }: { checks: CheckRollup }) => {
  const summary = rollupSummary(checks)
  const extra = checks.required_failing.length - SHOWN
  return (
    <div className="pr-rollup">
      <div className="pr-rollup-line">
        <RollupBar segments={rollupParts(checks)} label={summary} />
        <span className="mono pr-rollup-text" title={summary}>
          {checks.total === 0 ? '–' : rollupText(checks)}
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

export const PrCompactList = ({ prs }: { prs: PrSummary[] }) => (
  <ul className="pr-compact">
    {prs.map((p) => (
      <li key={`${p.repo}#${p.number}`} className="pr-compact-row">
        <div className="pr-text">
          <a className="pr-title" href={href({ name: 'pr', repo: p.repo, number: p.number })}>
            {p.title}
          </a>
          <span className="pr-meta">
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

const plainClick = (e: MouseEvent): boolean =>
  e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey

/** Anchor to a run page that records the clicked job as selected before the native navigation. */
export const JobLink = ({
  to,
  jobId,
  className,
  children,
}: {
  to: string
  jobId: number | null
  className?: string
  children: ReactNode
}) => {
  const dispatch = useAppDispatch()
  return (
    <a
      className={className}
      href={to}
      onClick={(e) => {
        if (jobId !== null && plainClick(e)) dispatch(selectJob(jobId))
      }}
    >
      {children}
    </a>
  )
}
