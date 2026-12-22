import type { ReactNode } from 'react'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { href } from '../../app/route'
import { runLink } from '../../app/runLink'
import { selectFavourite, toggleFavourite } from '../../app/workspaceSlice'
import { duration, pct } from '../../lib/format'
import { useNow } from '../../lib/now'
import { runName } from '../../lib/runName'
import { isFailedConclusion } from '../../model/conclusion'
import type { RunSummary } from '../../model/types'
import {
  Badge,
  ClipLink,
  Delta,
  Icon,
  RepoName,
  RouteLink,
  Sparkline,
  StatusIcon,
  Td,
  Tip,
  Tooltip,
  RelativeTime,
} from '../../ui'
import { rateTone } from '../fleet/derive'
import { RepoMark } from '../fleet/RepoMark'
import { Age } from '../overview/Age'
import { sparkLabel, sparkTone } from '../overview/derive'
import type { RepoCardData } from '../overview/types'
import { HealthDot, healthText, healthTone, noRuns } from './RepoHealth'

export type RepoSummaryProps = { card: RepoCardData; layout: 'card' | 'row' | 'compact' }

const failedOf = (card: RepoCardData): number =>
  card.sparkline.filter((p) => isFailedConclusion(p.conclusion)).length

export const SparkBars = ({ card, label }: { card: RepoCardData; label: string }) => (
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
        tip={last.title || last.workflow}
      >
        {last.title || last.workflow}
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

const FavouriteToggle = ({ repo }: { repo: string }) => {
  const dispatch = useAppDispatch()
  const favourite = useAppSelector((s) => selectFavourite(s, repo))
  return (
    <Tooltip title={favourite ? 'Remove from favourites' : 'Add to favourites'}>
      {(bind) => (
        <button
          type="button"
          {...bind}
          className={favourite ? 'rp-pin is-pinned' : 'rp-pin'}
          aria-pressed={favourite}
          aria-label={`Favourite ${repo}`}
          onClick={() => dispatch(toggleFavourite(repo))}
        >
          <Icon name="star" size={16} />
        </button>
      )}
    </Tooltip>
  )
}

const activity = (card: RepoCardData): string => {
  if (card.unread) return '–'
  const parts = [
    card.running > 0 ? `${card.running} running` : '',
    card.queued > 0 ? `${card.queued} queued` : '',
  ].filter(Boolean)
  return parts.length > 0 ? parts.join(' · ') : card.runs === undefined ? 'Idle' : String(card.runs)
}

const Card = ({ card }: { card: RepoCardData }) => {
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
          label="p50"
          tip="Median run duration over the last 7 days, and how it moved against the week before"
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

const Row = ({ card }: { card: RepoCardData }) => (
  <tr>
    <Td className="col-main">
      <span className="dt-name rp-name">
        <FavouriteToggle repo={card.repo} />
        <RepoMark repo={card.repo} size="sm" />
        <span className="rp-health-dot">
          <HealthDot health={card.health} />
        </span>
        <ClipLink
          className="rp-repo row-link"
          tip={card.repo}
          to={href({ name: 'repo', repo: card.repo, tab: 'overview' })}
        >
          <RepoName repo={card.repo} />
        </ClipLink>
        <span className="rp-health-badge">
          <Badge tone={healthTone[card.health]}>{healthText[card.health].label}</Badge>
        </span>
      </span>
    </Td>
    <Td label="Runs">
      <span className="rp-runs">
        <span className="mono rp-active">{activity(card)}</span>
        {card.sparkline.length > 0 ? (
          <span className="rp-spark">
            <SparkBars card={card} label={`Last ${card.sparkline.length} runs, ${failedOf(card)} failed`} />
          </span>
        ) : null}
      </span>
    </Td>
    <Td label="Success 7 d" className={`col-num mono ${rateTone(card.success_rate_7d)}`}>
      {pct(card.success_rate_7d)}
    </Td>
    <Td label="Median duration · 7d" className="col-num col-figure mono">
      <Delta pct={card.p50_trend_pct} />
      <span>{duration(card.p50_duration_s)}</span>
    </Td>
    <Td label="Open PRs" className="col-num mono">
      <OpenPrs card={card} />
    </Td>
    <Td label="Last run" className="col-last">
      <LastRun card={card} />
    </Td>
  </tr>
)

const LastRunAge = ({ run }: { run: RunSummary }) => (
  <Tooltip title={runName(run)}>
    {(bind) => (
      <RouteLink {...bind} className="hm-age" to={runLink(run)}>
        <Age at={run.created_at} />
      </RouteLink>
    )}
  </Tooltip>
)

const CompactRow = ({ card }: { card: RepoCardData }) => {
  const passed = card.sparkline.filter((p) => p.conclusion === 'success').length
  return (
    <tr>
      <Td label="Repository">
        <span className="dt-cell">
          <span className="hm-mark">
            <RepoMark repo={card.repo} size="sm" />
          </span>
          <HealthDot health={card.health} />
          <ClipLink
            className="hm-name hm-strong row-link"
            tip={card.repo}
            to={href({ name: 'repo', repo: card.repo, tab: 'overview' })}
          >
            <RepoName repo={card.repo} />
          </ClipLink>
        </span>
      </Td>
      <Td label="Runs" className="col-num mono hm-runs">
        {card.unread ? '–' : (card.runs ?? '–')}
      </Td>
      <Td label="Failed 24 h" className={`col-num mono ${card.failed_24h > 0 ? 'is-bad' : 'muted'}`}>
        {card.unread ? '–' : card.failed_24h}
      </Td>
      <Td label="Success 7 d" className={`col-num mono ${rateTone(card.success_rate_7d)}`}>
        {pct(card.success_rate_7d)}
      </Td>
      <Td label="p50" className="col-num mono hm-opt">
        {duration(card.p50_duration_s)}
      </Td>
      <Td label="Last runs" className="hm-opt">
        {card.sparkline.length > 0 ? (
          <SparkBars
            card={card}
            label={`Last ${card.sparkline.length} runs: ${passed} passed, ${failedOf(card)} failed`}
          />
        ) : (
          <span className="muted">–</span>
        )}
      </Td>
      <Td label="Last run" className="col-num mono">
        {card.last_run ? (
          <LastRunAge run={card.last_run} />
        ) : (
          <span className="muted">{card.unread ? noRuns(card) : '–'}</span>
        )}
      </Td>
    </tr>
  )
}

/** One repository with its health, activity, success, median duration, open pull requests and last run, as a card, a table row or a one-line row for the home. */
export const RepoSummary = ({ card, layout }: RepoSummaryProps) => {
  if (layout === 'card') return <Card card={card} />
  return layout === 'compact' ? <CompactRow card={card} /> : <Row card={card} />
}
