import { useMemo, type ReactNode } from 'react'
import { count, duration, pct, plural, usd } from '../../lib/format'
import { failedOf, ratesOf } from '../../lib/rates'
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
  const some = `from ${count(read)} of ${plural(all, 'run')}`
  if (pending > 0) return `${some}, still reading`
  if (read < all) return some
  return truncated ? `from the newest ${plural(all, 'run')}` : ''
}

const Failed = ({ job }: { job: JobStat }) => {
  const rates = ratesOf(job.runs - job.cancelled - job.failed, job.failed)
  return rates.failed === 0 ? (
    <span className="muted">0</span>
  ) : (
    <Tip tip={failedOf(rates)}>{pct(rates.failedPct)}</Tip>
  )
}

const Took = ({ job, top }: { job: JobStat; top: number }) =>
  job.runs === job.cancelled ? (
    <Tip tip="Every run of this job was cancelled.">
      <span className="muted">n/a</span>
    </Tip>
  ) : (
    <span className="trends-bar is-pair">
      <Meter
        label={`The slowest 5% of ${job.job} took ${duration(job.p95_s)} or more`}
        value={(100 * job.p95_s) / top}
        tone="neutral"
      />
      <span className="mono">
        {duration(job.p50_s)} · {duration(job.p95_s)}
      </span>
    </span>
  )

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
          <Th
            num
            className="tr-w-count"
            tip="Of the times the job passed or failed. A cancelled job does not count."
          >
            Failed
          </Th>
          <Th
            className="tr-w-time"
            tip="The first figure is the usual time: half of the times it passed or failed took this long or less. The second is what the slowest 5% reach, and the bar shows it on one scale for every row."
          >
            Usual and slowest 5%
          </Th>
          <Th
            num
            className="tr-w-count tr-opt"
            tip="How long the job usually waited for a runner: half of its runs waited this long or less."
          >
            Waited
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
              <Failed job={j} />
            </td>
            <td>
              <Took job={j} top={top} />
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
            Machine time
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
          <Th
            num
            className="tr-w-count tr-opt"
            tip="How long a job usually waited for this runner: half of the jobs waited this long or less."
          >
            Waited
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
  listed: string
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
  listed,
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
      meta={report ? [listed, coverageText(report.coverage)].filter(Boolean).join(' ') : undefined}
      data={rows}
      stale={isError && report !== undefined}
    >
      {body()}
    </Cell>
  )
}

/** The jobs of a repository in the range; the one whose slowest 5% took longest stands first. */
export const Jobs = ({ repo }: { repo: string }) => {
  const stats = useStats(repo)
  const all = stats.report?.jobs
  const jobs = useMemo(() => (all ?? []).toSorted((a, b) => b.p95_s - a.p95_s).slice(0, JOB_ROWS), [all])
  const total = all?.length ?? 0
  return (
    <StatsPanel
      id="trends-jobs"
      title="Jobs"
      info="The jobs of the finished runs of the range. The job whose slowest 5% took longest stands first."
      stats={stats}
      listed={total > JOB_ROWS ? `the ${JOB_ROWS} slowest of ${plural(total, 'job')}` : plural(total, 'job')}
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
      listed={plural(runners.length, 'runner')}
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
