import { useMemo, type ReactNode } from 'react'
import { duration, pct, plural, usd } from '../../lib/format'
import type { JobStat, RunnerStat, StatsCoverage } from '../../model/types'
import { Badge, Cell, ErrorState, Meter, Note, Skeleton, Table, Th, Tip, useFirstLoad } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { NothingInRange } from '../onboarding/empty'
import { useStats } from './api'

const JOB_ROWS = 100

const joined = (items: readonly string[]): string =>
  items.length < 2 ? (items[0] ?? '') : `${items.slice(0, -1).join(', ')} and ${items.at(-1)}`

/** Which runs of the range stand behind the figures; empty when all of them do. */
export const coverageText = ({
  runs_considered: all,
  runs_analysed: read,
  truncated,
  pending = 0,
}: StatsCoverage): string => {
  if (pending > 0) return `from ${read} of ${all} runs, still reading`
  if (read < all) return `from ${read} of ${all} runs`
  return truncated ? `from the newest ${plural(all, 'run')}` : ''
}

const JobRows = ({ jobs }: { jobs: JobStat[] }) => {
  const top = Math.max(1, ...jobs.map((j) => j.p95_s))
  return (
    <Table label="Jobs, the slowest first" className="tr-lines" sticky>
      <thead>
        <tr>
          <Th>Job</Th>
          <Th className="tr-w-name tr-opt">Workflow</Th>
          <Th num className="tr-w-count">
            Runs
          </Th>
          <Th num className="tr-w-count" tip="Failed and timed-out runs of the job.">
            Failed
          </Th>
          <Th
            className="tr-w-time"
            tip="The bar reaches the 95th percentile, on one scale for every row. The figures are the median and the 95th percentile."
          >
            Duration, median and p95
          </Th>
          <Th num className="tr-w-count tr-opt" tip="Median time the job waited for a runner.">
            Wait
          </Th>
          <Th
            num
            className="tr-w-count tr-opt"
            tip="Billed minutes: each job is rounded up to a full minute."
          >
            Billed
          </Th>
        </tr>
      </thead>
      <tbody>
        {jobs.map((j) => (
          <tr key={`${j.repo}/${j.workflow}/${j.job}`}>
            <td>
              <ClipText className="trends-label">{j.job}</ClipText>
            </td>
            <td className="tr-opt">
              <ClipText className="trends-sub">{j.workflow}</ClipText>
            </td>
            <td className="col-num mono">{j.runs}</td>
            <td className="col-num mono">
              {j.failed === 0 ? (
                <span className="muted">0</span>
              ) : (
                <Tip tip={`${j.failed} of ${plural(j.runs, 'run')} failed`}>
                  {pct((100 * j.failed) / Math.max(1, j.runs), 0)}
                </Tip>
              )}
            </td>
            <td>
              <span className="trends-bar is-pair">
                <Meter
                  label={`${j.job}, 95th percentile ${duration(j.p95_s)}`}
                  value={(100 * j.p95_s) / top}
                  tone="neutral"
                />
                <span className="mono">
                  {duration(j.p50_s)} · {duration(j.p95_s)}
                </span>
              </span>
            </td>
            <td className="col-num mono tr-opt">{duration(j.queue_p50_s)}</td>
            <td className="col-num mono tr-opt">{Math.round(j.billed_min)}m</td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

const RunnerRows = ({ runners }: { runners: RunnerStat[] }) => {
  const top = Math.max(1, ...runners.map((r) => r.runner_s))
  return (
    <Table label="Runners, the busiest first" className="tr-lines" sticky>
      <thead>
        <tr>
          <Th>Runner</Th>
          <Th num className="tr-w-count">
            Jobs
          </Th>
          <Th className="tr-w-time" tip="How long the jobs of this runner ran, added up.">
            Run time
          </Th>
          <Th
            num
            className="tr-w-count tr-opt"
            tip="Billed minutes: each job is rounded up to a full minute."
          >
            Billed
          </Th>
          <Th
            num
            className="tr-w-count"
            tip="Estimated from list prices. A dash is a runner without a known price."
          >
            Cost
          </Th>
          <Th num className="tr-w-count tr-opt" tip="Median time a job waited for this runner.">
            Wait
          </Th>
        </tr>
      </thead>
      <tbody>
        {runners.map((r) => (
          <tr key={`${r.runner}/${r.os}`}>
            <td>
              <span className="trends-runner">
                <ClipText className="trends-label">{r.runner}</ClipText>
                {r.runner.toLowerCase() === r.os.toLowerCase() ? null : <Badge tone="neutral">{r.os}</Badge>}
              </span>
            </td>
            <td className="col-num mono">{r.jobs}</td>
            <td>
              <span className="trends-bar">
                <Meter
                  label={`${r.runner}, ${duration(r.runner_s)}`}
                  value={(100 * r.runner_s) / top}
                  tone="neutral"
                />
                <span className="mono">{duration(r.runner_s)}</span>
              </span>
            </td>
            <td className="col-num mono tr-opt">{Math.round(r.billed_min)}m</td>
            <td className="col-num mono">{usd(r.cost_usd)}</td>
            <td className="col-num mono tr-opt">{duration(r.queue_p50_s)}</td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

type StatsPanelProps = {
  id: string
  title: string
  info: string
  stats: ReturnType<typeof useStats>
  count: string
  rows: readonly unknown[]
  unfiltered: readonly string[]
  empty: ReactNode
  children: ReactNode
}

const StatsPanel = ({
  id,
  title,
  info,
  stats,
  count,
  rows,
  unfiltered,
  empty,
  children,
}: StatsPanelProps) => {
  const { report, isLoading, isError, error, refetch } = stats
  const first = useFirstLoad(isLoading, report !== undefined)
  const body = (): ReactNode => {
    if (isError && report === undefined) return <ErrorState error={error} onRetry={() => void refetch()} />
    if (first) return <Skeleton lines={8} />
    if (rows.length === 0) return empty
    return (
      <>
        {unfiltered.length > 0 ? (
          <Note icon="info">Not filtered by {joined(unfiltered)}: every run of the range counts.</Note>
        ) : null}
        {children}
      </>
    )
  }
  return (
    <Cell
      id={id}
      size="fill"
      title={title}
      info={info}
      meta={report ? [count, coverageText(report.coverage)].filter(Boolean).join(' ') : undefined}
      data={rows}
      stale={isError && report !== undefined}
    >
      {body()}
    </Cell>
  )
}

/** The jobs of a repository in the range, the slowest first by the 95th percentile of their duration. */
export const Jobs = ({ repo }: { repo: string }) => {
  const stats = useStats(repo)
  const all = stats.report?.jobs
  const jobs = useMemo(() => (all ?? []).toSorted((a, b) => b.p95_s - a.p95_s).slice(0, JOB_ROWS), [all])
  const total = all?.length ?? 0
  return (
    <StatsPanel
      id="trends-jobs"
      title="Jobs"
      info="The jobs of the completed runs of the range, the slowest first by the 95th percentile of their duration."
      stats={stats}
      count={total > JOB_ROWS ? `the ${JOB_ROWS} slowest of ${total} jobs` : plural(total, 'job')}
      rows={jobs}
      unfiltered={stats.unnarrowed}
      empty={
        <NothingInRange
          title="No job in this range"
          why="A job shows here once a run of the range has finished and its jobs were read."
        />
      }
    >
      <JobRows jobs={jobs} />
    </StatsPanel>
  )
}

/** The runners those jobs ran on, the busiest first, with their billed minutes and estimated cost. */
export const Runners = ({ repo }: { repo: string }) => {
  const stats = useStats(repo)
  const all = stats.report?.runners
  const runners = useMemo(() => (all ?? []).toSorted((a, b) => b.runner_s - a.runner_s), [all])
  return (
    <StatsPanel
      id="trends-runners"
      title="Runners"
      info="The runners the jobs of the range ran on, the busiest first."
      stats={stats}
      count={plural(runners.length, 'runner')}
      rows={runners}
      unfiltered={stats.runnersByWorkflow ? ['workflow', ...stats.unnarrowed] : stats.unnarrowed}
      empty={
        <NothingInRange
          title="No runner in this range"
          why="A runner shows here once a job that started in the range has finished."
        />
      }
    >
      <RunnerRows runners={runners} />
    </StatsPanel>
  )
}
