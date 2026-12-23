import { href } from '../../app/route'
import { runLink } from '../../app/runLink'
import { count, duration } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { runName } from '../../lib/runName'
import { ClipLink, RepoName, RouteLink, Table, Td, Th, Tooltip } from '../../ui'
import { RepoMark } from '../fleet/RepoMark'
import { COUNTED, countedRuns, judgedOn, passedShare, reasonParts, reasonText } from '../repos/fleetRepos'
import { ratesIn, slotLabel, type HistoryWindow } from '../repos/history'
import { HealthDot, noRuns } from '../repos/RepoHealth'
import { RunBars } from '../repos/RunBars'
import { Age } from './Age'
import type { RepoCardData } from './types'

const Runs = ({ card }: { card: RepoCardData }) => {
  const { runs, ofAll, tip } = countedRuns(card)
  if (!ofAll) return runs
  return (
    <Tooltip title={tip} description={COUNTED}>
      {(bind) => (
        <span {...bind}>
          {runs} <span className="muted">{ofAll}</span>
        </span>
      )}
    </Tooltip>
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
  const { who, what, where, more } = reasonParts(card, now)
  return (
    <Tooltip title={reasonText(card, now)} description={judgedOn(card)}>
      {(bind) => (
        <span {...bind} className="hm-reason">
          {who ? <span className="clip">{who}</span> : null}
          <span className="hm-reason-what">
            {what}
            {where}
            {more}
          </span>
        </span>
      )}
    </Tooltip>
  )
}

type RowProps = { card: RepoCardData; window: HistoryWindow | undefined; per: string; now: number }

const HealthRow = ({ card, window, per, now }: RowProps) => {
  const { failed } = ratesIn(card.history)
  const share = passedShare(card)
  return (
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
        <span className="hm-under">
          <Why card={card} now={now} />
        </span>
      </Td>
      <Td label="Health" className="hm-why">
        <Why card={card} now={now} />
      </Td>
      <Td label="Runs" className="col-num mono hm-runs">
        <Runs card={card} />
      </Td>
      <Td label={per} className="hm-opt">
        {card.history && window ? <RunBars history={card.history} window={window} /> : null}
      </Td>
      <Td label="Failed" className={`hm-fail col-num mono ${failed > 0 ? 'is-bad' : 'muted'}`}>
        {card.unread ? '–' : count(failed)}
      </Td>
      <Td label="Success" className={`col-num mono ${share.tone}`.trim()}>
        {share.text}
      </Td>
      <Td label="Duration" className="col-num mono hm-opt">
        {duration(card.history?.main.p50_s)}
      </Td>
      <Td label="Last run" className="col-num mono hm-last">
        <LastRun card={card} />
      </Td>
    </tr>
  )
}

export type HealthTableProps = { repos: readonly RepoCardData[]; window: HistoryWindow | undefined }

/** Repositories one line each: their health and why, what their runs of the range did, how long they take and when the last one was. The panel says which columns fit. */
export const HealthTable = ({ repos, window }: HealthTableProps) => {
  const now = useNow(RELATIVE_TICK_MS)
  const per = slotLabel(window)
  return (
    <Table className="hm-table" label="Repositories by health">
      <thead>
        <tr>
          <Th className="hm-w-repo">Repository</Th>
          <Th className="hm-why">Health</Th>
          <Th
            num
            className="hm-w-runs hm-runs"
            tip="Runs of every branch that passed or failed, and of how many when the range had more: those that were cancelled or skipped, have not finished, or are older and were not read."
          >
            Runs
          </Th>
          <Th
            className="hm-w-bars hm-opt"
            tip="When these runs started, the failed ones in red at the foot. Each row is scaled to its own busiest slot."
          >
            {per}
          </Th>
          <Th num className="hm-w-fail hm-fail" tip="How many of these runs failed or timed out">
            Failed
          </Th>
          <Th
            num
            className="hm-w-rate"
            tip="How many of these runs passed. Under 5 runs it is a count, not a share."
          >
            Success
          </Th>
          <Th
            num
            className="hm-w-time hm-opt"
            tip="How long the workflow that takes most of the run time usually takes"
          >
            Duration
          </Th>
          <Th num className="hm-w-age hm-last" tip="How long ago the latest run started">
            Last run
          </Th>
        </tr>
      </thead>
      <tbody>
        {repos.map((r) => (
          <HealthRow key={r.repo} card={r} window={window} per={per} now={now} />
        ))}
      </tbody>
    </Table>
  )
}
