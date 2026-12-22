import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { useTimeRange } from '../../app/range'
import { useNow } from '../../lib/now'
import { dateTime, duration, plural } from '../../lib/format'
import type { QueueGroup, QueueRepo, RunSummary, SaturationSeries } from '../../model/types'
import {
  Badge,
  Cell,
  Donut,
  ErrorState,
  Meter,
  Skeleton,
  Table,
  Td,
  Th,
  Trendline,
  capped,
  useFirstLoad,
} from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { NothingInRange } from '../onboarding/empty'
import { useQueue } from './api'
import { Chart } from './charts'
import { bucketsFor } from './derive'
import { jobsByLabel } from './shares'
import { headcount, kindLabel, runnersLine, skippedLine, waitTone } from './queue'

const LABEL_ROWS = 12

const LabelRows = ({ labels }: { labels: QueueGroup[] }) => {
  const top = Math.max(1, ...labels.map((g) => g.wait_p95_s))
  return (
    <Table label="Queue wait by runner label" className="queue-labels" sticky stack>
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
            <Td className="col-main">
              <span className="trends-runner">
                <ClipText className="dt-name">{g.label}</ClipText>
                <Badge tone="neutral">{kindLabel(g.kind)}</Badge>
              </span>
            </Td>
            <Td className="col-num mono" label="Jobs">
              {g.jobs}
            </Td>
            <Td className="queue-wait" label="Wait p50 · p95">
              <span className="trends-bar">
                <Meter label={`p95 ${duration(g.wait_p95_s)}`} value={(100 * g.wait_p95_s) / top} />
                <span className="mono">
                  {duration(g.wait_p50_s)} ·{' '}
                  <Badge tone={waitTone(g.wait_p95_s)}>{duration(g.wait_p95_s)}</Badge>
                </span>
              </span>
            </Td>
            <Td className="col-num mono" label="Run p50 · p95">
              {duration(g.exec_p50_s)} · {duration(g.exec_p95_s)}
            </Td>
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
  <Table label="Concurrent jobs by runner label" className="queue-capacity" sticky stack>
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
          <Td className="col-main">
            <ClipText className="dt-name">{s.label}</ClipText>
          </Td>
          <Td label="Running">
            <Trendline
              values={s.running}
              label={`${s.label} running jobs over the range, peak ${s.peak_running}`}
            />
          </Td>
          <Td className="col-num mono" label="Peak running">
            {s.peak_running}
          </Td>
          <Td label="Waiting">
            <Trendline
              values={s.waiting}
              tone="warn"
              label={`${s.label} jobs waiting for a runner over the range, peak ${s.peak_waiting}`}
            />
          </Td>
          <Td className="col-num mono" label="Peak waiting">
            {s.peak_waiting}
          </Td>
          <Td className="col-num mono" label="Runners">
            {headcount(s) ?? '–'}
          </Td>
        </tr>
      ))}
    </tbody>
  </Table>
)

const noRuns: RunSummary[] = []

/** Job wait percentiles, sampled run wait and runner capacity for the selected scope. */
export const Queue = ({ repo, runs = noRuns }: { repo: string; runs?: RunSummary[] }) => {
  const { mode } = useConfig()
  const time = useTimeRange()
  const now = useNow(60_000)
  const frame = useMemo(() => bucketsFor(runs, time, mode !== 'demo', now, false), [runs, time, mode, now])
  const hasWait = frame.buckets.some((bucket) => bucket.queueP50 !== null)
  const { data, isLoading, isError, error, refetch } = useQueue(repo)
  const first = useFirstLoad(isLoading, data !== undefined)
  const { rows: labels, hidden: hiddenLabels } = useMemo(
    () =>
      capped(
        (data?.labels ?? []).toSorted((a, b) => b.wait_p95_s - a.wait_p95_s),
        LABEL_ROWS,
      ),
    [data],
  )
  const fleet = repo === ''
  const own = fleet ? undefined : data?.repos.find((r) => r.repo === repo)
  const { rows: repos, hidden: hiddenRepos } = useMemo(
    () =>
      capped(
        (data?.repos ?? []).toSorted((a, b) => b.wait_p95_s - a.wait_p95_s),
        LABEL_ROWS,
      ),
    [data],
  )
  const skipped = data ? skippedLine(data.skipped) : ''

  const jobMix = (
    <Cell
      id="queue-job-mix"
      title="Job mix by runner label"
      span="narrow"
      size="s"
      info="Job counts by runner label explain workload distribution; they do not measure queue wait."
      data={data?.labels ?? []}
    >
      {first ? (
        <Skeleton lines={3} />
      ) : labels.length > 0 ? (
        <Donut data={jobsByLabel(data?.labels ?? [])} label="Jobs by runner label" unit="jobs" />
      ) : (
        <p className="muted">No started jobs in this range.</p>
      )}
    </Cell>
  )

  if (isError && data === undefined)
    return (
      <div className="tr-grid">
        <Cell id="trends-queue-error" title="Queue time" span="full">
          <div className="tr-slot">
            <ErrorState error={error} onRetry={() => void refetch()} />
          </div>
        </Cell>
      </div>
    )
  return (
    <>
      <div className="tr-grid">
        {hasWait ? (
          <Cell
            id="queue-run-wait"
            title="Median queue wait per run"
            span="full"
            size="m"
            info="Median positive queue time reported by completed runs in the available run sample, grouped by run creation time. Zero and absent values are excluded, so empty intervals are bridged by the line. This differs from the per-job percentiles below, which come from a separate scan."
            data={frame.buckets}
          >
            <div className="tr-metric">
              <Chart
                label="Median positive reported run wait over time"
                frame={frame}
                axis="seconds"
                series={[
                  {
                    id: 'wait',
                    kind: 'line',
                    tone: 'queue',
                    label: 'Run wait p50',
                    values: frame.buckets.map((bucket) => bucket.queueP50),
                    format: duration,
                  },
                ]}
                detail={(bucket) => plural(bucket.runs, 'sampled run')}
                vacant={() => 'No positive run wait reported in this interval'}
              />
            </div>
          </Cell>
        ) : null}
        <Cell
          id="trends-queue"
          title="Job wait by runner label"
          span="full"
          size="m"
          info="Wait is the time before a job starts. Run time measures execution. The median is p50. For p95, 95% of jobs waited that long or less. The scan covers started jobs in the newest runs. Bars show p95 wait on one shared scale, longest waits first."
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
              <Skeleton lines={5} />
            ) : labels.length === 0 ? (
              <NothingInRange
                title="No started jobs in this range"
                why="Widen the time range or wait for a job to start."
              />
            ) : (
              <>
                <LabelRows labels={labels} />
                {hiddenLabels > 0 ? (
                  <p className="muted tr-none">
                    The {LABEL_ROWS} slowest of {data?.labels.length} runner labels.
                  </p>
                ) : null}
              </>
            )}
            {skipped ? <p className="muted tr-coverage">{skipped}</p> : null}
          </div>
        </Cell>
        {fleet ? jobMix : null}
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
              {first ? (
                <Skeleton lines={4} />
              ) : repos.length === 0 ? (
                <p className="muted">No repository reported a started job in this range.</p>
              ) : (
                <RepoRows repos={repos} />
              )}
              {hiddenRepos > 0 ? (
                <p className="muted tr-none">
                  The {LABEL_ROWS} slowest of {data?.repos.length} repositories.
                </p>
              ) : null}
            </div>
          </Cell>
        ) : null}
      </div>
      <div className="tr-grid fill-last">
        {fleet ? null : jobMix}
        <Cell
          id="trends-saturation"
          title="Concurrency and runner capacity"
          span={fleet ? 'full' : 'narrow'}
          size="grow"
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
            {data && runnersLine(data) ? <p className="muted tr-coverage">{runnersLine(data)}</p> : null}
          </div>
        </Cell>
      </div>
    </>
  )
}
