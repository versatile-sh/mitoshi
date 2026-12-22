import { duration, pct, plural, usd } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import { Stat, StatGrid, type SeeAll, type StatTone } from '../../ui'
import { CiStats } from './CiStats'
import { moveOf, type Move } from './compare'
import type { Frame, Summary } from './derive'

export type TrendTilesProps = {
  runs: RunSummary[]
  summary: Summary
  previous: Summary | null
  frame: Frame
  scope?: 'tile' | 'repo' | 'trends'
  loading?: boolean
  jobsPending?: boolean
  stale?: boolean
  fleetTotals?: boolean
  drill?: Partial<Record<'runs' | 'failure' | 'cost' | 'flight', SeeAll>>
}

const NO_DRILL: NonNullable<TrendTilesProps['drill']> = {}

type Trend = { values: (number | null)[]; color: string; kind?: 'line' | 'bars' }

const rateTone = (rate: number | null): StatTone =>
  rate === null ? 'neutral' : rate <= 10 ? 'ok' : rate <= 30 ? 'warn' : 'danger'

const deltaOf = (move: Move | null) =>
  move === null ? {} : { delta: { text: move.text, tone: move.tone, ...(move.dir ? { dir: move.dir } : {}) } }

/** Run outcomes, timing and health for a single time range and optional equal-length baseline. `jobsPending` says that a missing wait or cost is still being read. */
export const TrendTiles = ({
  runs,
  summary: s,
  previous,
  frame,
  scope = 'trends',
  loading = false,
  jobsPending = false,
  stale = false,
  fleetTotals = false,
  drill = NO_DRILL,
}: TrendTilesProps) => {
  const prefix = scope === 'trends' ? 'trends-tile' : scope
  const { buckets } = frame
  const missing = (text: string) => (jobsPending ? 'Reading the jobs…' : text)
  const common = (title: string, value: string, sub: string, trend?: Trend) => ({
    title,
    value: loading ? '–' : value,
    sub: loading ? 'Loading…' : sub,
    stale,
    menu: { data: { title, value, detail: sub } },
    ...(trend
      ? {
          spark: {
            ...trend,
            values: loading ? [] : trend.values,
            label: `${title} by interval, oldest first`,
          },
        }
      : {}),
  })
  const prev = loading ? null : previous
  const baseline = prev ? ' Changes compare with the preceding period of equal length.' : ''
  return (
    <div className="ci-metrics">
      <StatGrid>
        <Stat
          id={`${prefix}-runs`}
          {...(drill.runs ? { drill: drill.runs } : {})}
          info={`Workflow runs started in the range, including active runs. The columns show starts per interval.${baseline}`}
          {...common(
            'Workflow runs',
            String(s.runs),
            `${s.runs - s.running} completed · ${s.running} active`,
            { values: s.runs ? buckets.map((b) => b.runs) : [], color: 'var(--accent)', kind: 'bars' },
          )}
          {...deltaOf(moveOf(s.runs, prev?.runs ?? null, 'neutral'))}
        />
        <Stat
          id={scope === 'repo' ? 'repo-failure-rate' : `${prefix}-failure`}
          {...(drill.failure ? { drill: drill.failure } : {})}
          info={`Failed and timed-out runs as a share of finished runs. Cancelled and skipped runs are excluded.${baseline}`}
          tone={loading ? 'neutral' : rateTone(s.failureRate)}
          {...common(
            'Failure rate',
            pct(s.failureRate, 1),
            s.finished ? `${s.failed} of ${s.finished} failed` : 'No finished runs',
            {
              values: buckets.map((b) => (b.finished ? (100 * b.failed) / b.finished : null)),
              color: 'var(--failure)',
              kind: 'bars',
            },
          )}
          {...deltaOf(moveOf(s.failureRate, prev?.failureRate ?? null, 'lower'))}
        />
        <Stat
          id={`${prefix}-p50`}
          info={`Median elapsed time of finished runs. The 95th percentile shows how long the slowest runs take.${baseline}`}
          {...common(
            'Median duration',
            duration(s.p50),
            s.p95 === null ? 'No finished runs' : `p95 ${duration(s.p95)} · ${plural(s.finished, 'run')}`,
            { values: buckets.map((b) => b.p50), color: 'var(--viz-1)' },
          )}
          {...deltaOf(moveOf(s.p50, prev?.p50 ?? null, 'lower'))}
        />
        <Stat
          id={`${prefix}-queue`}
          info={
            fleetTotals
              ? 'Median runner wait reported by the server for the entire fleet. The line shows the median of the runs read here.'
              : `Median positive wait reported by completed runs. Missing and zero values are excluded.${baseline}`
          }
          {...common(
            'Median queue wait',
            duration(s.queueP50),
            s.queueP50 === null
              ? missing('No wait samples')
              : fleetTotals
                ? 'Across the fleet'
                : 'Runs with a recorded wait',
            { values: buckets.map((b) => b.queueP50), color: 'var(--chart-queue)' },
          )}
          {...deltaOf(fleetTotals ? null : moveOf(s.queueP50, prev?.queueP50 ?? null, 'lower'))}
        />
      </StatGrid>
      <StatGrid compact>
        <Stat
          id={`${prefix}-cost`}
          {...(drill.cost ? { drill: drill.cost } : {})}
          info={`Estimated runner cost at list prices in USD.${fleetTotals ? '' : baseline}`}
          {...common(
            'Estimated cost',
            usd(s.costUsd),
            s.costUsd === null
              ? missing('No billing data')
              : fleetTotals
                ? 'Fleet total · USD'
                : 'Priced runs · USD',
          )}
          {...deltaOf(fleetTotals ? null : moveOf(s.costUsd, prev?.costUsd ?? null, 'lower'))}
        />
        <CiStats
          runs={runs}
          loading={loading}
          idPrefix={scope}
          stale={stale}
          {...(drill.flight ? { flight: drill.flight } : {})}
        />
      </StatGrid>
      {prev && scope !== 'trends' ? (
        <p className="ci-baseline">Changes vs. previous period · {plural(prev.finished, 'finished run')}</p>
      ) : null}
    </div>
  )
}
