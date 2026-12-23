import { duration, pct, plural, usd } from '../../lib/format'
import { failedOf, RATE_COUNTS } from '../../lib/rates'
import type { RunSummary } from '../../model/types'
import { Stat, StatGrid, type SeeAll, type StatTone } from '../../ui'
import { CiStats } from './CiStats'
import { moveOf, type Move } from './compare'
import { failureOf, type Frame, type Summary } from './derive'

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
  /** How many repositories the figures are about: one alone is not called every one. */
  repos?: number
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
  repos,
  drill = NO_DRILL,
}: TrendTilesProps) => {
  const prefix = scope === 'trends' ? 'trends-tile' : scope
  const { buckets } = frame
  const everywhere = fleetTotals && repos !== 1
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
  const baseline = prev ? ' Changes are against the same length of time just before.' : ''
  return (
    <div className="ci-metrics">
      <StatGrid>
        <Stat
          id={`${prefix}-runs`}
          {...(drill.runs ? { drill: drill.runs } : {})}
          info={`Runs that started in the range, also those still running. The columns show how many started in each interval.${baseline}`}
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
          info={`${RATE_COUNTS}${baseline}`}
          tone={loading ? 'neutral' : rateTone(s.failureRate)}
          {...common('Failure rate', pct(s.failureRate, 1), failedOf({ failed: s.failed, of: s.finished }), {
            values: buckets.map(failureOf),
            color: 'var(--failure)',
            kind: 'bars',
          })}
          {...deltaOf(moveOf(s.failureRate, prev?.failureRate ?? null, 'lower'))}
        />
        <Stat
          id={`${prefix}-p50`}
          info={`How long a finished run usually takes: half of them took this long or less. Below it stands what the slowest 5% reach.${baseline}`}
          {...common(
            'Usual duration',
            duration(s.p50),
            s.p95 === null
              ? 'No finished runs'
              : `Slowest 5%: ${duration(s.p95)} · ${plural(s.finished, 'run')}`,
            { values: buckets.map((b) => b.p50), color: 'var(--viz-1)' },
          )}
          {...deltaOf(moveOf(s.p50, prev?.p50 ?? null, 'lower'))}
        />
        <Stat
          id={`${prefix}-queue`}
          info={
            fleetTotals
              ? `How long a run usually waits for a runner${everywhere ? ', in every repository' : ''}. The line shows the usual wait of the runs that were read here.`
              : `How long a finished run usually waited for a runner: half of those that waited took this long or less.${baseline}`
          }
          {...common(
            'Usual waiting time',
            duration(s.queueP50),
            s.queueP50 === null
              ? missing('No wait was reported')
              : everywhere
                ? 'In every repository'
                : 'Of the runs that waited',
            { values: buckets.map((b) => b.queueP50), color: 'var(--chart-queue)' },
          )}
          {...deltaOf(fleetTotals ? null : moveOf(s.queueP50, prev?.queueP50 ?? null, 'lower'))}
        />
      </StatGrid>
      <StatGrid compact>
        <Stat
          id={`${prefix}-cost`}
          {...(drill.cost ? { drill: drill.cost } : {})}
          info={`What the runs cost at list prices, in US dollars.${fleetTotals ? '' : baseline}`}
          {...common(
            'Estimated cost',
            usd(s.costUsd),
            s.costUsd === null
              ? missing('No run has a price')
              : everywhere
                ? 'Every repository, in USD'
                : 'Runs with a price, in USD',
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
    </div>
  )
}
