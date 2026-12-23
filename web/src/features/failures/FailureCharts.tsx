import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { useTimeRange } from '../../app/range'
import { HeatGrid, RankBars, TimeSeries } from '../../lib/chart'
import { count } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { usePrefs } from '../../lib/prefs'
import type { RunSummary } from '../../model/types'
import { capped, Cell, Segmented, Skeleton } from '../../ui'
import { usePickedFirst } from '../fleet/pickedFirst'
import { GuidedEmpty } from '../onboarding/empty'
import { windowOf } from '../trends/derive'
import {
  filterRows,
  hours,
  mostOf,
  rhythmOf,
  stackOf,
  weekdays,
  type FailedRow,
  type FailFilter,
} from './fleetCauses'

const BARS = 50

const mostNoun = { jobs: 'job', steps: 'step', tests: 'test' } as const

type ChartProps = {
  runs: RunSummary[]
  rows: FailedRow[]
  filter: FailFilter
  loading: boolean
  room: boolean
  onFilter: (next: Partial<FailFilter>) => void
}

type MostProps = ChartProps & { toOf?: (id: string) => string }

const isFinished = (r: RunSummary): boolean => r.status === 'completed'

const nothingOf = (runs: readonly RunSummary[], failed: string): string =>
  runs.some(isFinished) ? failed : 'No run finished in the range.'

/** The failed runs of the page by day and kind, or by the hour of the week they happen at. */
export const OverTime = ({ runs, rows, filter, loading, room, onFilter }: ChartProps) => {
  const time = useTimeRange()
  const { mode } = useConfig()
  const { timezone } = usePrefs()
  const now = useNow(RELATIVE_TICK_MS)
  const byHour = filter.over === 'hours'
  const span = useMemo(() => {
    if (mode !== 'demo') return windowOf(time, now)
    const at = runs.map((r) => Date.parse(r.created_at))
    return at.length > 0 ? { from: Math.min(...at), to: Math.max(...at) } : windowOf(time, now)
  }, [mode, runs, time, now])
  const drawn = useMemo(
    () => filterRows(rows, filter, timezone, byHour ? 'slot' : undefined),
    [rows, filter, timezone, byHour],
  )
  const stack = useMemo(() => stackOf(drawn, span, timezone), [drawn, span, timezone])
  const rhythm = useMemo(() => rhythmOf(drawn, timezone), [drawn, timezone])
  return (
    <Cell
      id="failures-over-time"
      size={room ? 'fill' : 'm'}
      title="Over time"
      info="Failed runs by the time they finished, each counted once under its main cause. By hour shows the weekday and the hour they happen at, in the time zone of the portal; choose a cell to see its runs."
      data={stack.series.flatMap((s) =>
        s.values.map((v, i) => ({
          from: new Date(stack.axis.from + i * stack.size).toISOString(),
          kind: s.label,
          runs: v ?? 0,
        })),
      )}
      actions={
        <Segmented
          label="Group failures by"
          value={filter.over}
          options={[
            { value: 'days', label: 'By day' },
            { value: 'hours', label: 'By hour' },
          ]}
          onChange={(over) => onFilter({ over })}
        />
      }
    >
      {loading ? (
        <Skeleton lines={5} />
      ) : drawn.length === 0 ? (
        <GuidedEmpty
          title="No failed run to draw"
          why={nothingOf(runs, 'Nothing failed in the range with these filters.')}
        />
      ) : byHour ? (
        <HeatGrid
          label="Failed runs by weekday and hour"
          kind="count"
          rows={weekdays}
          cols={hours}
          values={rhythm}
          onPick={(day, hour) => {
            const slot = `${day}-${hour}`
            onFilter({ slot: slot === filter.slot ? '' : slot })
          }}
        />
      ) : (
        <TimeSeries
          label="Failed runs by kind"
          form="stack"
          kind="count"
          axis={stack.axis}
          size={stack.size}
          series={stack.series}
        />
      )}
    </Cell>
  )
}

/** The jobs, steps or tests behind most of the failed runs. A tick filters the page; with `toOf` each is a link instead. */
export const Most = ({ runs, rows, filter, loading, room, onFilter, toOf }: MostProps) => {
  const { timezone } = usePrefs()
  const ranked = useMemo(
    () => mostOf(filterRows(rows, filter, timezone, 'most'), filter.by),
    [rows, filter, timezone],
  )
  const picked = filter.most ? [filter.most] : []
  const [sorted, press] = usePickedFirst({
    rows: ranked,
    picked,
    onPick: (id) => onFilter({ most: id === filter.most ? '' : id }),
  })
  const { rows: drawn, hidden } = capped(sorted, BARS)
  const noun = mostNoun[filter.by]
  return (
    <Cell
      id="failures-most"
      size={room ? 'fill' : 'grow'}
      title="What fails most"
      info="Failed runs per job, per first failed step and per test, one count for each run. The same name in two repositories is two bars. Tick one to see only its runs."
      meta={hidden > 0 ? `${count(drawn.length)} of ${count(sorted.length)}` : undefined}
      data={ranked.map((r) => ({ [noun]: r.label, repository: r.note ?? '', failed_runs: r.value }))}
      actions={
        <Segmented
          label="Count by"
          value={filter.by}
          options={[
            { value: 'jobs', label: 'Jobs' },
            { value: 'steps', label: 'Steps' },
            { value: 'tests', label: 'Tests' },
          ]}
          onChange={(by) => onFilter({ by, most: '' })}
        />
      }
    >
      {loading ? (
        <Skeleton lines={5} />
      ) : ranked.length === 0 ? (
        <GuidedEmpty
          title={`No failing ${noun} known`}
          why={
            rows.length === 0
              ? nothingOf(runs, 'Nothing failed in the range.')
              : rows.some((r) => r.read)
                ? `No ${noun} is named by the failed runs read so far.`
                : `The ${noun}s of a failed run are known once it was read.`
          }
        />
      ) : (
        <RankBars
          label={`Failed runs by ${noun}`}
          kind="count"
          rows={toOf ? drawn.map((r) => Object.assign({ to: toOf(r.id) }, r)) : drawn}
          picked={picked}
          onPick={press}
        />
      )}
    </Cell>
  )
}
