import { useState } from 'react'
import { HeatGrid } from '../../lib/chart'
import { Cell, ErrorState, Segmented, Skeleton } from '../../ui'
import { NothingFound } from '../performance/NothingFound'
import { readsLine, seenJobs } from '../performance/reads'
import { hasHeat, type QueuePlan } from './plan'
import './queue.css'

const DAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']
const HOURS = Array.from({ length: 24 }, (_, h) => `${String(h).padStart(2, '0')}:00`)

type Measure = 'p95' | 'p50' | 'jobs'

const measures: { value: Measure; label: string }[] = [
  { value: 'p95', label: 'Slowest 5%' },
  { value: 'p50', label: 'Usual' },
  { value: 'jobs', label: 'Jobs' },
]

const bounds = [10, 60, 300] as const

const names: Record<Measure, string> = { p95: 'Wait of the slowest 5%', p50: 'Usual wait', jobs: 'Jobs' }

export type HoursPanelProps = {
  plan: QueuePlan | undefined
  error: unknown
  onRetry: () => void
  stale: boolean
}

/** When jobs wait: the wait of every hour of the week, or how many jobs came in it. */
export const HoursPanel = ({ plan, error, onRetry, stale }: HoursPanelProps) => {
  const [measure, setMeasure] = useState<Measure>('p95')
  const reads = plan ? readsLine(plan.reads) : ''
  return (
    <Cell
      id="queue-hours"
      size="fill"
      title="When jobs wait"
      info="Jobs by the hour they were created in, in the time zone of the display settings. Slowest 5%: 5 of 100 jobs of that hour waited this long or longer. Usual: half of them waited this long or less. An empty square had no job."
      data={plan?.heat}
      stale={stale}
      actions={<Segmented label="Measure" value={measure} options={measures} onChange={setMeasure} />}
    >
      {error !== undefined && !plan ? (
        <ErrorState error={error} onRetry={onRetry} />
      ) : !plan ? (
        <Skeleton lines={6} />
      ) : hasHeat(plan.heat) ? (
        <div className="queue-hours">
          <HeatGrid
            label={`${names[measure]} by weekday and hour`}
            rows={DAYS}
            cols={HOURS}
            values={plan.heat[measure]}
            kind={measure === 'jobs' ? 'count' : 'seconds'}
            bounds={measure === 'jobs' ? undefined : bounds}
          />
          {reads ? <p className="queue-print">{reads}</p> : null}
        </div>
      ) : (
        <NothingFound
          title="No started job in this range"
          why="The hours are drawn here once jobs ran inside the selected time range."
          seen={{ ...seenJobs(plan.coverage), missing: reads }}
        />
      )}
    </Cell>
  )
}
