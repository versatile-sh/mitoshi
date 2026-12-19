import { href } from '../../app/route'
import { duration, pct, relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Badge, Delta, RouteLink, Sparkline, StatusIcon, Tip } from '../../ui'
import type { ReactNode } from 'react'
import { sparkLabel, sparkTone } from './derive'
import type { Health, RepoCardData } from './types'
import { rateTone } from '../fleet/derive'
import { RepoMark } from '../fleet/RepoMark'

export const healthText: Record<Health, { label: string; tip: string }> = {
  ok: { label: 'Healthy', tip: 'Recent runs are passing.' },
  warn: { label: 'Needs attention', tip: 'Recent runs show failures or slowdowns.' },
  failing: { label: 'Failing', tip: 'Recent runs are failing.' },
  unknown: { label: 'Not enough data', tip: 'Not enough runs yet to judge.' },
}

export const HealthDot = ({ health }: { health: Health }) => (
  <Tip tip={`${healthText[health].label}. ${healthText[health].tip}`}>
    <span
      className={`health-dot is-${health}`}
      role="img"
      aria-label={`Health: ${healthText[health].label}`}
    />
  </Tip>
)

const RepoStat = ({
  label,
  tip,
  tone,
  children,
}: {
  label: string
  tip: string
  tone?: string
  children: ReactNode
}) => (
  <div className="repo-stat">
    <dt>
      <Tip tip={tip}>{label}</Tip>
    </dt>
    <dd className={tone ?? ''}>{children}</dd>
  </div>
)

export const RepoCard = ({ card }: { card: RepoCardData }) => {
  const now = useNow()
  const last = card.last_run
  const failed = card.sparkline.filter(
    (p) => p.conclusion === 'failure' || p.conclusion === 'timed_out',
  ).length
  const passed = card.sparkline.filter((p) => p.conclusion === 'success').length
  return (
    <article className="repo-card" aria-label={card.repo}>
      <header className="repo-card-head">
        <RepoMark repo={card.repo} size="sm" />
        <HealthDot health={card.health} />
        <h3 className="repo-name">
          <RouteLink to={href({ name: 'repo', repo: card.repo, tab: 'overview' })}>{card.repo}</RouteLink>
        </h3>
        <Badge tone="neutral" title="Default branch">
          {card.default_branch}
        </Badge>
      </header>
      <dl className="repo-stats">
        <RepoStat label="Active" tip="Runs running now, and runs waiting for a runner">
          {card.running}
          <span className="muted repo-stat-sub"> · {card.queued} queued</span>
        </RepoStat>
        {card.runs !== undefined && (
          <RepoStat
            label="Runs"
            tip="Runs created in the selected range, counted beyond the recent runs the list keeps"
          >
            {card.runs}
          </RepoStat>
        )}
        <RepoStat
          label="Failed 24 h"
          tip="Runs that failed or timed out in the last 24 hours"
          tone={card.failed_24h > 0 ? 'is-bad' : ''}
        >
          {card.failed_24h}
        </RepoStat>
        <RepoStat
          label="Success 7 d"
          tip="Share of finished runs that passed in the last 7 days"
          tone={rateTone(card.success_rate_7d)}
        >
          {pct(card.success_rate_7d)}
        </RepoStat>
        <RepoStat
          label="p50"
          tip="Median run duration over the last 7 days, and how it moved against the week before"
        >
          {duration(card.p50_duration_s)}
          <Delta pct={card.p50_trend_pct} />
        </RepoStat>
        <RepoStat label="Open PRs" tip="Pull requests open right now">
          <RouteLink
            to={href({ name: 'repo', repo: card.repo, tab: 'prs' })}
            aria-label={`${card.open_prs} open pull requests of ${card.repo}`}
          >
            {card.open_prs}
          </RouteLink>
        </RepoStat>
      </dl>
      <div className="repo-spark">
        {card.sparkline.length > 0 ? (
          <Sparkline
            label={`Last ${card.sparkline.length} runs: ${passed} passed, ${failed} failed`}
            points={card.sparkline.map((p) => ({
              value: p.duration_s,
              tone: sparkTone(p.conclusion),
              label: sparkLabel(p),
            }))}
          />
        ) : (
          <span className="muted repo-spark-empty">No runs yet</span>
        )}
        <span className="repo-spark-caption muted">
          <Tip tip="One bar per run, oldest to newest. Height is duration, colour is the outcome.">
            Last 20 runs
          </Tip>
        </span>
      </div>
      <footer className="repo-last">
        {last ? (
          <>
            <StatusIcon status={last.status} conclusion={last.conclusion} />
            <RouteLink
              className="repo-last-title"
              to={href({ name: 'run', repo: last.repo, id: last.id, attempt: last.attempt })}
              title={last.title || last.workflow}
            >
              {last.title || last.workflow}
            </RouteLink>
            <span className="muted mono repo-last-time">{relative(last.created_at, now)}</span>
          </>
        ) : (
          <span className="muted">Runs will show here once a workflow starts.</span>
        )}
      </footer>
    </article>
  )
}
