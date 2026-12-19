import { useMemo } from 'react'
import { duration, pct, plural, usd } from '../../lib/format'
import type { JobStat, RunnerStat, StatsCoverage } from '../../model/types'
import { Badge, Cell, Donut, DonutSkeleton, ErrorState, Meter, Skeleton, Table, Th, Tip, useFirstLoad } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { NothingInRange } from '../onboarding/empty'
import { useStats } from './api'
import { Note } from './parts'
import { jobsByOs, runnerTime } from './shares'

const JOB_ROWS = 25
const RUNNER_ROWS = 15

const joined = (items: string[]): string =>
  items.length < 2 ? (items[0] ?? '') : `${items.slice(0, -1).join(', ')} and ${items.at(-1)}`

const coverageLine = (c: StatsCoverage): string => {
  const base = `Counted from the newest completed runs of the range: ${c.runs_analysed} of ${c.runs_considered} runs analysed`
  const unread = (c.runs_failed > 0 ? `, ${c.runs_failed} could not be read` : '') + (c.pending ? `, ${c.pending} still loading` : '')
  const cut = c.truncated ? '. The scan hit its limit, so older runs of the range are left out.' : '.'
  return `${base}${unread}${cut}`
}

const JobRows = ({ jobs }: { jobs: JobStat[] }) => {
  const top = Math.max(1, ...jobs.map((j) => j.p95_s))
  return (
    <Table label="Jobs by p95 duration" sticky>
      <thead>
        <tr>
          <th scope="col">Job</th>
          <Th num>Runs</Th>
          <Th num tip="Failed and timed-out runs of the job over all its runs in the scan.">
            Failure rate
          </Th>
          <th scope="col">Duration p50 and p95</th>
          <Th num>Queue p50</Th>
          <Th num>Billed min</Th>
        </tr>
      </thead>
      <tbody>
        {jobs.map((j) => (
          <tr key={`${j.repo}/${j.workflow}/${j.job}`}>
            <td className="trends-name">
              <ClipText className="trends-label">{j.job}</ClipText>
              <ClipText className="trends-sub">{j.workflow}</ClipText>
            </td>
            <td className="col-num mono">{j.runs}</td>
            <td className="col-num mono">
              {j.runs === 0 ? (
                '–'
              ) : (
                <Tip tip={`${j.failed} failed, ${j.cancelled} cancelled of ${plural(j.runs, 'run', 'runs')}`}>
                  {pct((100 * j.failed) / j.runs, 0)}
                </Tip>
              )}
            </td>
            <td className="trends-bar-cell">
              <span className="trends-bar">
                <Meter label={`p95 ${duration(j.p95_s)}`} value={(100 * j.p95_s) / top} />
                <span className="mono">
                  {duration(j.p50_s)} · {duration(j.p95_s)}
                </span>
              </span>
            </td>
            <td className="col-num mono">{duration(j.queue_p50_s)}</td>
            <td className="col-num mono">{Math.round(j.billed_min)}</td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

const RunnerRows = ({ runners }: { runners: RunnerStat[] }) => (
  <Table label="Runners by runner time" sticky>
    <thead>
      <tr>
        <th scope="col">Runner</th>
        <Th num>Jobs</Th>
        <Th num>Runner time</Th>
        <Th num>Billed min</Th>
        <Th num>Cost</Th>
        <Th num>Queue p50</Th>
      </tr>
    </thead>
    <tbody>
      {runners.map((r) => (
        <tr key={`${r.runner}/${r.os}`}>
          <td className="trends-name">
            <span className="trends-runner">
              <ClipText className="trends-label">{r.runner}</ClipText>
              <Badge tone="neutral">{r.os}</Badge>
            </span>
          </td>
          <td className="col-num mono">{r.jobs}</td>
          <td className="col-num mono">{duration(r.runner_s)}</td>
          <td className="col-num mono">{Math.round(r.billed_min)}</td>
          <td className="col-num mono">{usd(r.cost_usd)}</td>
          <td className="col-num mono">{duration(r.queue_p50_s)}</td>
        </tr>
      ))}
    </tbody>
  </Table>
)

/** The slowest jobs and the runners behind the repository's runs in the range, from the server's analysis of its newest completed runs. */
export const Jobs = ({ repo }: { repo: string }) => {
  const { report, isLoading, isError, error, refetch, unnarrowed, runnersByWorkflow } = useStats(repo)
  const first = useFirstLoad(isLoading, report !== undefined)
  const jobs = useMemo(
    () => (report?.jobs ?? []).toSorted((a, b) => b.p95_s - a.p95_s).slice(0, JOB_ROWS),
    [report],
  )
  const runners = useMemo(
    () => (report?.runners ?? []).toSorted((a, b) => b.runner_s - a.runner_s).slice(0, RUNNER_ROWS),
    [report],
  )
  const notes = [
    unnarrowed.length > 0
      ? `The server cannot narrow jobs and runners by ${joined(unnarrowed)}: they cover every run of the range.`
      : '',
    runnersByWorkflow ? 'Runners are not split by workflow, so the workflow filter leaves them whole.' : '',
  ].filter(Boolean)

  if (isError && report === undefined)
    return (
      <div className="tr-grid">
        <Cell id="trends-jobs-error" title="Jobs and runners" span="full">
          <div className="tr-slot">
            <ErrorState error={error} onRetry={() => void refetch()} />
          </div>
        </Cell>
      </div>
    )
  return (
    <div className="tr-grid">
      <Cell
        id="trends-jobs"
        title="Slowest jobs"
        span="full"
        info="Jobs ranked by the p95 of their duration across the newest completed runs of the range. The failure rate is failed and timed-out runs over all runs of the job."
        meta={first ? undefined : plural(report?.jobs.length ?? 0, 'job', 'jobs')}
        data={jobs}
        stale={isError && report !== undefined}
      >
        <div className="tr-slot">
          {first ? (
            <Skeleton lines={6} />
          ) : jobs.length === 0 ? (
            <NothingInRange
              title="No job data in this range"
              why="Jobs appear here once completed runs with job details fall inside the selected range and filters."
            />
          ) : (
            <>
              <JobRows jobs={jobs} />
              {(report?.jobs.length ?? 0) > JOB_ROWS ? (
                <p className="muted tr-none">
                  The {JOB_ROWS} slowest of {report?.jobs.length} jobs.
                </p>
              ) : null}
            </>
          )}
          {report ? <p className="muted tr-coverage">{coverageLine(report.coverage)}</p> : null}
          {notes.map((n) => (
            <p key={n} className="muted tr-coverage">
              {n}
            </p>
          ))}
        </div>
      </Cell>
      <Cell
        id="trends-runners"
        title="Runners"
        span="full"
        info="The runners the jobs ran on: how many jobs, how much runner time, billed minutes (rounded up per job), estimated cost and the median wait for a runner."
        meta={first ? undefined : plural(report?.runners.length ?? 0, 'runner', 'runners')}
        data={runners}
        stale={isError && report !== undefined}
      >
        <div className="tr-slot">
          {first ? (
            <>
              <div className="donut-pair fill-grid">
                <DonutSkeleton />
                <DonutSkeleton />
              </div>
              <Skeleton lines={4} />
            </>
          ) : runners.length === 0 ? (
            <NothingInRange
              title="No runner data in this range"
              why="Runners appear here once jobs that started inside the selected range have finished."
            />
          ) : (
            <>
              <div className="donut-pair fill-grid">
                <Donut data={jobsByOs(runners)} label="Jobs by runner OS" unit="jobs" />
                <Donut data={runnerTime(runners)} label="Runner time by runner" format={duration} />
              </div>
              <RunnerRows runners={runners} />
            </>
          )}
          <Note
            means="Cost is estimated from list prices and shows a dash for a runner with no known price."
            good="Billed minutes close to runner time, and a queue p50 of seconds."
          />
        </div>
      </Cell>
    </div>
  )
}
