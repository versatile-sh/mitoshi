import { useMemo } from 'react'
import { dateTime, duration, plural } from '../../lib/format'
import type { QueueGroup, QueueReport, QueueRepo, SaturationSeries } from '../../model/types'
import {
  Badge,
  Cell,
  Donut,
  DonutSkeleton,
  ErrorState,
  Meter,
  Skeleton,
  Table,
  Th,
  Trendline,
  capped,
  useFirstLoad,
} from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { NothingInRange } from '../onboarding/empty'
import { useQueue } from './api'
import { Note } from './parts'
import { jobsByLabel } from './shares'
import { headcount, kindLabel, runnersLine, skippedLine, waitTone } from './queue'

const LABEL_ROWS = 12

const coverageLine = (c: QueueReport['coverage']): string => {
  const base = `Counted from the newest runs of the range: ${c.runs_analysed} of ${c.runs_considered} runs analysed`
  const unread = c.runs_failed > 0 ? `, ${c.runs_failed} could not be read` : ''
  const loading = c.pending ? `, ${c.pending} still loading` : ''
  return `${base}${unread}${loading}${c.truncated ? '. The scan hit its limit, so older runs of the range are left out.' : '.'}`
}

const LabelRows = ({ labels }: { labels: QueueGroup[] }) => {
  const top = Math.max(1, ...labels.map((g) => g.wait_p95_s))
  return (
    <Table label="Queue wait by runner label">
      <thead>
        <tr>
          <th scope="col">Runner label</th>
          <Th num>Jobs</Th>
          <th scope="col">Wait p50 and p95</th>
          <Th num tip="Time from the job being started to it finishing, the other half of the job's time.">
            Run p50 · p95
          </Th>
        </tr>
      </thead>
      <tbody>
        {labels.map((g) => (
          <tr key={g.label}>
            <td className="trends-name">
              <span className="trends-runner">
                <ClipText className="dt-name">{g.label}</ClipText>
                <Badge tone="neutral">{kindLabel(g.kind)}</Badge>
              </span>
            </td>
            <td className="col-num mono">{g.jobs}</td>
            <td className="trends-bar-cell">
              <span className="trends-bar">
                <Meter label={`p95 ${duration(g.wait_p95_s)}`} value={(100 * g.wait_p95_s) / top} />
                <span className="mono">
                  {duration(g.wait_p50_s)} ·{' '}
                  <Badge tone={waitTone(g.wait_p95_s)}>{duration(g.wait_p95_s)}</Badge>
                </span>
              </span>
            </td>
            <td className="col-num mono">
              {duration(g.exec_p50_s)} · {duration(g.exec_p95_s)}
            </td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

const RepoRows = ({ repos }: { repos: QueueRepo[] }) => {
  const top = Math.max(1, ...repos.map((r) => r.wait_p95_s))
  return (
    <Table label="Queue wait by repository">
      <thead>
        <tr>
          <th scope="col">Repository</th>
          <Th num>Jobs</Th>
          <th scope="col">Wait p50 and p95</th>
        </tr>
      </thead>
      <tbody>
        {repos.map((r) => (
          <tr key={r.repo}>
            <td className="trends-name">
              <ClipText className="dt-name">{r.repo}</ClipText>
            </td>
            <td className="col-num mono">{r.jobs}</td>
            <td className="trends-bar-cell">
              <span className="trends-bar">
                <Meter label={`p95 ${duration(r.wait_p95_s)}`} value={(100 * r.wait_p95_s) / top} />
                <span className="mono">
                  {duration(r.wait_p50_s)} ·{' '}
                  <Badge tone={waitTone(r.wait_p95_s)}>{duration(r.wait_p95_s)}</Badge>
                </span>
              </span>
            </td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

const SaturationRows = ({ series }: { series: SaturationSeries[] }) => (
  <Table label="Concurrent jobs by runner label">
    <thead>
      <tr>
        <th scope="col">Runner label</th>
        <th scope="col">Running</th>
        <Th num>Peak</Th>
        <th scope="col">Waiting</th>
        <Th num>Peak</Th>
        <Th
          num
          tip="Self-hosted runners busy of those online, from the runner list GitHub returns to the token."
        >
          Runners
        </Th>
      </tr>
    </thead>
    <tbody>
      {series.map((s) => (
        <tr key={s.label}>
          <td className="trends-name">
            <ClipText className="dt-name">{s.label}</ClipText>
          </td>
          <td className="trends-bar-cell">
            <Trendline
              values={s.running}
              label={`${s.label} running jobs over the range, peak ${s.peak_running}`}
            />
          </td>
          <td className="col-num mono">{s.peak_running}</td>
          <td className="trends-bar-cell">
            <Trendline
              values={s.waiting}
              tone="warn"
              label={`${s.label} jobs waiting for a runner over the range, peak ${s.peak_waiting}`}
            />
          </td>
          <td className="col-num mono">{s.peak_waiting}</td>
          <td className="col-num mono">{headcount(s) ?? '–'}</td>
        </tr>
      ))}
    </tbody>
  </Table>
)

/** Queue wait and runner saturation of one repository, or of every readable one when `repo` is empty: p50 and p95 wait per runner label, and concurrent running and waiting jobs over the range. */
export const Queue = ({ repo }: { repo: string }) => {
  const { data, isLoading, isError, error, refetch } = useQueue(repo)
  const first = useFirstLoad(isLoading, data !== undefined)
  const { rows: labels, hidden: hiddenLabels } = useMemo(() => capped(data?.labels ?? [], LABEL_ROWS), [data])
  const fleet = repo === ''
  const own = fleet ? undefined : data?.repos.find((r) => r.repo === repo)
  const { rows: repos, hidden: hiddenRepos } = useMemo(() => capped(data?.repos ?? [], LABEL_ROWS), [data])
  const skipped = data ? skippedLine(data.skipped) : ''

  if (isError && data === undefined)
    return (
      <div className="tr-grid">
        <Cell id="trends-queue-error" title="Queue time" span="full" size="s">
          <div className="tr-slot">
            <ErrorState error={error} onRetry={() => void refetch()} />
          </div>
        </Cell>
      </div>
    )
  return (
    <div className="tr-grid">
      <Cell
        id="trends-queue"
        title="Queue wait"
        span="full"
        size="m"
        info="Time from a job being created to a runner starting it, per runner label: GitHub-hosted, larger, self-hosted and ARC scale sets. The percentiles are nearest rank over the jobs that started in the newest runs of the range."
        meta={
          first
            ? undefined
            : own
              ? `${plural(own.jobs, 'job', 'jobs')} · p50 ${duration(own.wait_p50_s)} · p95 ${duration(own.wait_p95_s)}`
              : undefined
        }
        data={labels}
        stale={isError && data !== undefined}
      >
        <div className="tr-slot">
          {first ? (
            <>
              <DonutSkeleton />
              <Skeleton lines={5} />
            </>
          ) : labels.length === 0 ? (
            <NothingInRange
              title="No started jobs in this range"
              why="Queue wait appears here once jobs of this repository start inside the selected range."
            />
          ) : (
            <>
              <Donut data={jobsByLabel(data?.labels ?? [])} label="Jobs by runner label" unit="jobs" />
              <LabelRows labels={labels} />
              {hiddenLabels > 0 ? (
                <p className="muted tr-none">
                  The {LABEL_ROWS} slowest of {data?.labels.length} runner labels.
                </p>
              ) : null}
            </>
          )}
          {data ? <p className="muted tr-coverage">{coverageLine(data.coverage)}</p> : null}
          {skipped ? <p className="muted tr-coverage">{skipped}</p> : null}
          <Note
            means="How long a job sat queued before a runner picked it up, split from how long it then ran."
            good="A p95 wait of seconds. Above a minute the pool is short of runners for that label."
          />
        </div>
      </Cell>
      {fleet ? (
        <Cell
          id="queue-repos"
          title="Queue wait by repository"
          span="narrow"
          size="m"
          info="The p50 and p95 wait of the started jobs of each repository, slowest first."
          meta={first ? undefined : plural(data?.repos.length ?? 0, 'repository', 'repositories')}
          data={repos}
          stale={isError && data !== undefined}
        >
          <div className="tr-slot">
            {first ? <Skeleton lines={4} /> : repos.length === 0 ? null : <RepoRows repos={repos} />}
            {hiddenRepos > 0 ? (
              <p className="muted tr-none">
                The {LABEL_ROWS} slowest of {data?.repos.length} repositories.
              </p>
            ) : null}
          </div>
        </Cell>
      ) : null}
      <Cell
        id="trends-saturation"
        title="Runner saturation"
        span="narrow"
        size="m"
        info="Peak concurrent jobs per interval of the range, per runner label. Jobs waiting while others run mean the pool is full."
        meta={
          first || !data || data.saturation.series.length === 0
            ? undefined
            : `${dateTime(Date.parse(data.saturation.since))} to ${dateTime(Date.parse(data.saturation.until))}`
        }
        data={data?.saturation.series ?? []}
        stale={isError && data !== undefined}
      >
        <div className="tr-slot">
          {first ? (
            <Skeleton lines={4} />
          ) : !data || data.saturation.series.length === 0 ? (
            <NothingInRange
              title="No concurrency to show"
              why="Saturation appears here once jobs ran or waited inside the selected range."
            />
          ) : (
            <SaturationRows series={data.saturation.series} />
          )}
          <p className="muted tr-coverage">{data ? runnersLine(data) : ''}</p>
        </div>
      </Cell>
    </div>
  )
}
