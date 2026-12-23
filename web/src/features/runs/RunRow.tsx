import { memo } from 'react'
import { href } from '../../app/route'
import { runLink } from '../../app/runLink'
import { duration, relative, shortSha } from '../../lib/format'
import { runName, runWorkflowLine } from '../../lib/runName'
import { DEPENDABOT } from '../../lib/workflow'
import type { RunSummary } from '../../model/types'
import { Chip, ClipLink, Delta, Moment, RepoName, RouteLink, SeverityBadge, StatusIcon, Td } from '../../ui'
import { RepoMark } from '../fleet/RepoMark'
import { useElapsed } from './elapsed'

type Verdict = 'worse' | 'better'

/** What a row says of a run, in plain values: a list that comes in again draws only the rows that say something new. */
export type RunRowProps = {
  to: string
  name: string
  flow: string | null
  branch: string | undefined
  commit: string
  actor: string | undefined
  event: string | undefined
  status: RunSummary['status']
  conclusion: RunSummary['conclusion']
  at: string
  again: string | undefined
  started: string
  seconds: number
  change: number | null
  verdict: Verdict | null
  done: number
  jobs: number
  findings: number
  worst: RunSummary['top_severity']
  repo?: string | undefined
  inside?: boolean
}

const changeOf = (trend: RunSummary['trend']): Pick<RunRowProps, 'change' | 'verdict'> =>
  trend && (trend.verdict === 'worse' || trend.verdict === 'better')
    ? { change: trend.delta_pct, verdict: trend.verdict }
    : { change: null, verdict: null }

/** A run as its row says it at an instant. What starts the updates of Dependabot goes without saying. */
export const rowOf = (r: RunSummary, now: number): RunRowProps => {
  const own = r.workflow === DEPENDABOT
  return {
    to: runLink(r),
    name: runName(r),
    flow: runWorkflowLine(r),
    branch: r.branch,
    commit: r.sha ? shortSha(r.sha) : '',
    actor: own ? undefined : r.actor,
    event: own ? undefined : r.event,
    status: r.status,
    conclusion: r.conclusion,
    at: r.created_at,
    again: r.started_at,
    started: relative(r.created_at, now),
    seconds: r.duration_s,
    ...changeOf(r.trend),
    done: r.jobs_done,
    jobs: r.jobs_total,
    findings: r.findings,
    worst: r.top_severity,
  }
}

type Timed = Pick<RunRowProps, 'status' | 'at' | 'again' | 'seconds'>

const Ticking = ({ status, at, again, seconds }: Timed) =>
  duration(useElapsed({ status, created_at: at, started_at: again ?? null, duration_s: seconds }))

const Jobs = ({ running, done, jobs }: { running: boolean; done: number; jobs: number }) =>
  running && jobs > 0 ? (
    <span className="run-done" style={{ ['--done' as string]: done / jobs }}>
      {done}/{jobs}
    </span>
  ) : (
    jobs || '–'
  )

/** One run in a list of runs. With `repo` it also says where it ran; `inside` stands under the line of a group and leaves out what that line says. */
export const RunRow = memo(({ repo, inside = false, ...r }: RunRowProps) => {
  const running = r.status !== 'completed'
  return (
    <tr className={inside ? 'is-inside' : undefined}>
      <Td className="col-run col-main">
        <StatusIcon status={r.status} conclusion={r.conclusion} />
        <div className="row-text">
          <ClipLink className="row-title row-link" tip={r.name} to={r.to}>
            {r.name}
          </ClipLink>
          <span className="row-meta">
            {r.flow && !inside ? <span className="run-flow truncate">{r.flow}</span> : null}
            {r.branch ? <Chip icon="branch">{r.branch}</Chip> : null}
            {r.commit ? <Chip icon="commit">{r.commit}</Chip> : null}
            {r.actor || r.event ? (
              <span className="run-rest">
                {r.actor ? <span>{r.actor}</span> : null}
                {r.event ? <span className="run-event">{r.event}</span> : null}
              </span>
            ) : null}
          </span>
        </div>
      </Td>
      {repo ? (
        <Td label="Repository" className="col-repo">
          <span className="dt-name">
            <RepoMark repo={repo} size="sm" />
            <RouteLink className="goes" to={href({ name: 'repo', repo, tab: 'runs' })}>
              <RepoName repo={repo} />
            </RouteLink>
          </span>
        </Td>
      ) : null}
      <Td label="Started" className="col-num mono muted">
        <Moment at={r.at}>{r.started}</Moment>
      </Td>
      <Td label="Duration" className="col-num col-took mono">
        {r.verdict ? <Delta pct={r.change} verdict={r.verdict} /> : null}
        <span>
          {running ? (
            <Ticking status={r.status} at={r.at} again={r.again} seconds={r.seconds} />
          ) : (
            duration(r.seconds)
          )}
        </span>
      </Td>
      <Td
        label="Jobs"
        unit={r.jobs === 1 ? 'job' : 'jobs'}
        className={r.jobs > 0 ? 'col-num col-jobs mono muted' : 'col-num is-none muted'}
      >
        <Jobs running={running} done={r.done} jobs={r.jobs} />
      </Td>
      {r.findings > 0 ? (
        <Td label="Findings" className="col-num col-findings">
          <span className="mono">{r.findings}</span>
          {r.worst ? <SeverityBadge severity={r.worst} /> : null}
        </Td>
      ) : (
        <Td label="Findings" className="col-num is-none muted">
          –
        </Td>
      )}
    </tr>
  )
})
RunRow.displayName = 'RunRow'
