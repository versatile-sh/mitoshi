import type { ReactNode } from 'react'
import { href } from '../../app/route'
import { duration, pct } from '../../lib/format'
import { useNow } from '../../lib/now'
import { runName } from '../../lib/runName'
import { isFailedConclusion } from '../../model/conclusion'
import { Badge, ClipLink, Delta, RouteLink, Sparkline, StatusIcon, Tip, RelativeTime } from '../../ui'
import { rateTone } from '../fleet/derive'
import { RepoMark } from '../fleet/RepoMark'
import { sparkLabel, sparkTone } from '../overview/derive'
import type { RepoCardData } from '../overview/types'
import { HealthDot, noRuns } from './RepoHealth'

const failedOf = (card: RepoCardData): number =>
  card.sparkline.filter((p) => isFailedConclusion(p.conclusion)).length

const SparkBars = ({ card, label }: { card: RepoCardData; label: string }) => (
  <Sparkline
    label={label}
    points={card.sparkline.map((p) => ({
      value: p.duration_s,
      tone: sparkTone(p.conclusion),
      label: sparkLabel(p),
    }))}
  />
)

const LastRun = ({ card }: { card: RepoCardData }) => {
  const now = useNow(60_000)
  const last = card.last_run
  if (!last) return <span className="muted">{noRuns(card)}</span>
  return (
    <span className="repo-run">
      <StatusIcon status={last.status} conclusion={last.conclusion} />
      <ClipLink
        className="repo-last-title"
        to={href({ name: 'run', repo: last.repo, id: last.id, attempt: last.attempt })}
        tip={runName(last)}
      >
        {runName(last)}
      </ClipLink>
      <span className="muted mono repo-last-time">
        <RelativeTime at={last.created_at} now={now} />
      </span>
    </span>
  )
}

const OpenPrs = ({ card }: { card: RepoCardData }) =>
  card.unread ? (
    <span className="muted">–</span>
  ) : (
    <RouteLink
      to={href({ name: 'repo', repo: card.repo, tab: 'prs' })}
      aria-label={`${card.open_prs} open pull requests of ${card.repo}`}
    >
      {card.open_prs}
    </RouteLink>
  )

const CardStat = ({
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

/** One repository of the Dashboard as a card: its health, activity, success, usual duration and last run. */
export const RepoSummary = ({ card }: { card: RepoCardData }) => {
  const failed = failedOf(card)
  const passed = card.sparkline.filter((p) => p.conclusion === 'success').length
  return (
    <article className="repo-card" aria-label={card.repo}>
      <header className="repo-card-head">
        <RepoMark repo={card.repo} size="sm" />
        <HealthDot health={card.health} />
        <h3 className="repo-name">
          <ClipLink to={href({ name: 'repo', repo: card.repo, tab: 'overview' })} tip={card.repo}>
            {card.repo}
          </ClipLink>
        </h3>
        <Tip tip="Default branch">
          <Badge tone="neutral">{card.default_branch}</Badge>
        </Tip>
      </header>
      <dl className="repo-stats">
        <CardStat label="Active" tip="Runs running now, and runs waiting for a runner">
          {card.running}
          <span className="muted repo-stat-sub"> · {card.queued} queued</span>
        </CardStat>
        {card.runs !== undefined && (
          <CardStat
            label="Runs"
            tip="Runs created in the selected range, counted beyond the recent runs the list keeps"
          >
            {card.runs}
          </CardStat>
        )}
        <CardStat
          label="Failed 24 h"
          tip="Runs that failed or timed out in the last 24 hours"
          tone={card.failed_24h > 0 ? 'is-bad' : ''}
        >
          {card.failed_24h}
        </CardStat>
        <CardStat
          label="Success 7 d"
          tip="Share of finished runs that passed in the last 7 days"
          tone={rateTone(card.success_rate_7d)}
        >
          {pct(card.success_rate_7d)}
        </CardStat>
        <CardStat
          label="Usual time"
          tip="How long a run usually took in the last 7 days, and how that moved against the week before"
        >
          {duration(card.p50_duration_s)}
          <Delta pct={card.p50_trend_pct} />
        </CardStat>
        <CardStat label="Open PRs" tip="Pull requests open right now">
          <OpenPrs card={card} />
        </CardStat>
      </dl>
      <div className="repo-spark">
        {card.sparkline.length > 0 ? (
          <SparkBars
            card={card}
            label={`Last ${card.sparkline.length} runs: ${passed} passed, ${failed} failed`}
          />
        ) : (
          <span className="muted repo-spark-empty">{noRuns(card)}</span>
        )}
        <span className="repo-spark-caption muted">
          <Tip tip="One bar per run, oldest to newest. Height is duration, colour is the outcome.">
            Last 20 runs
          </Tip>
        </span>
      </div>
      <footer className="repo-last">
        {card.last_run ? (
          <LastRun card={card} />
        ) : (
          <span className="muted">
            {card.unread ? noRuns(card) : 'Runs will show here once a workflow starts.'}
          </span>
        )}
      </footer>
    </article>
  )
}
