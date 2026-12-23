import { href } from '../../app/route'
import { runLink } from '../../app/runLink'
import { duration, pct } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { runName } from '../../lib/runName'
import { isFailedConclusion } from '../../model/conclusion'
import { ClipLink, RepoName, RouteLink, Sparkline, Table, Td, Th, Tooltip } from '../../ui'
import { rateTone } from '../fleet/derive'
import { RepoMark } from '../fleet/RepoMark'
import { judgedOn, reasonParts, reasonText } from '../repos/fleetRepos'
import { HealthDot, noRuns } from '../repos/RepoHealth'
import { Age } from './Age'
import { sparkLabel, sparkTone } from './derive'
import type { RepoCardData } from './types'

const LastRuns = ({ card: { sparkline } }: { card: RepoCardData }) => {
  if (sparkline.length === 0) return <span className="muted">–</span>
  const passed = sparkline.filter((p) => p.conclusion === 'success').length
  const failed = sparkline.filter((p) => isFailedConclusion(p.conclusion)).length
  return (
    <Sparkline
      label={`Last ${sparkline.length} runs: ${passed} passed, ${failed} failed`}
      points={sparkline.map((p) => ({
        value: p.duration_s,
        tone: sparkTone(p.conclusion),
        label: sparkLabel(p),
      }))}
    />
  )
}

const LastRun = ({ card }: { card: RepoCardData }) => {
  const run = card.last_run
  if (!run) return <span className="muted">{card.unread ? noRuns(card) : '–'}</span>
  return (
    <Tooltip title={runName(run)}>
      {(bind) => (
        <RouteLink {...bind} className="goes" to={runLink(run)}>
          <Age at={run.created_at} />
        </RouteLink>
      )}
    </Tooltip>
  )
}

const Why = ({ card, now }: { card: RepoCardData; now: number }) => {
  const { who, what } = reasonParts(card, now)
  return (
    <Tooltip title={reasonText(card, now)} description={judgedOn(card)}>
      {(bind) => (
        <span {...bind} className="hm-reason">
          {who ? <span className="clip">{who}</span> : null}
          <span className="hm-reason-what">{what}</span>
        </span>
      )}
    </Tooltip>
  )
}

const HealthRow = ({ card, now }: { card: RepoCardData; now: number }) => (
  <tr>
    <Td label="Repository">
      <span className="dt-cell">
        <RepoMark repo={card.repo} size="sm" />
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
    <Td label="Health" className="hm-why">
      <Why card={card} now={now} />
    </Td>
    <Td label="Runs" className="col-num mono hm-runs">
      {card.unread ? '–' : (card.runs ?? '–')}
    </Td>
    <Td label="Failed 24 h" className={`hm-fail col-num mono ${card.failed_24h > 0 ? 'is-bad' : 'muted'}`}>
      {card.unread ? '–' : card.failed_24h}
    </Td>
    <Td label="Success 7 d" className={`col-num mono ${rateTone(card.success_rate_7d)}`}>
      {pct(card.success_rate_7d)}
    </Td>
    <Td label="Median 7 d" className="col-num mono hm-opt">
      {duration(card.p50_duration_s)}
    </Td>
    <Td label="Last 20 runs" className="hm-opt">
      <LastRuns card={card} />
    </Td>
    <Td label="Last run" className="col-num mono hm-last">
      <LastRun card={card} />
    </Td>
  </tr>
)

/** Repositories one line each: their health and why, what failed, how long a run takes and when the last one was. The panel says which columns fit. */
export const HealthTable = ({ repos }: { repos: readonly RepoCardData[] }) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <Table className="hm-table" label="Repositories by health">
      <thead>
        <tr>
          <Th className="hm-w-repo">Repository</Th>
          <Th className="hm-why">Health</Th>
          <Th num className="hm-w-count hm-runs" tip="Runs created in the selected time range">
            Runs
          </Th>
          <Th num className="hm-w-fail hm-fail" tip="Runs that failed or timed out in the last 24 hours">
            Failed 24h
          </Th>
          <Th num className="hm-w-rate" tip="Share of finished runs that passed in the last 7 days">
            Pass 7d
          </Th>
          <Th num className="hm-w-time hm-opt" tip="Median run duration over the last 7 days">
            Median 7d
          </Th>
          <Th
            className="hm-w-spark hm-opt"
            tip="One bar per run, oldest to newest. Height is duration, colour is the outcome."
          >
            Last 20
          </Th>
          <Th num className="hm-w-age hm-last" tip="How long ago the latest run started">
            Last run
          </Th>
        </tr>
      </thead>
      <tbody>
        {repos.map((r) => (
          <HealthRow key={r.repo} card={r} now={now} />
        ))}
      </tbody>
    </Table>
  )
}
