import { pct, plural } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import { Cell, Meter, Skeleton } from '../../ui'
import { NothingInRange } from '../onboarding/empty'
import { durationBands } from './metrics'
import './distribution.css'

/** Share of finished runs in each duration band, with absolute counts. */
export const DurationDistribution = ({
  runs,
  loading,
  stale,
  id,
}: {
  runs: RunSummary[]
  loading: boolean
  stale: boolean
  id: string
}) => {
  const bands = durationBands(runs)
  const total = bands.reduce((sum, band) => sum + band.count, 0)
  return (
    <Cell
      id={id}
      title="Run duration distribution"
      size="s"
      body="chart"
      stale={stale}
      info="Share of finished runs in each duration range. Exact boundary values count in the longer range. Cancelled and skipped runs are excluded."
      meta={loading ? undefined : plural(total, 'finished run')}
      data={bands}
    >
      {loading ? (
        <Skeleton lines={5} />
      ) : !total ? (
        <NothingInRange
          title="No finished runs"
          why="Choose a wider time range or wait for a workflow to finish."
        />
      ) : (
        <ul className="duration-bands">
          {bands.map(({ label, count, share }) => (
            <li key={label}>
              <span>{label}</span>
              <Meter value={share} label={`Runs lasting ${label.toLowerCase()}`} />
              <span className="mono">{count}</span>
              <span className="mono muted">{pct(share, 1)}</span>
            </li>
          ))}
        </ul>
      )}
    </Cell>
  )
}
