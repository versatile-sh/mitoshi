import { timeLabel, useTimeRange } from '../../app/range'
import { duration, pct, usd } from '../../lib/format'
import { Cell, Skeleton, useFirstLoad } from '../../ui'
import { totalsOf } from '../fleet/derive'
import { useFleetRuns } from '../fleet/api'
import { useOverview } from './api'

type Tile = {
  id: string
  title: string
  info: string
  value: string
  sub: string
  bad?: boolean
}

const dash = '–'

export const Tiles = () => {
  const time = useTimeRange()
  const fleet = useFleetRuns()
  const runs = fleet.runs
  const { data, currentData, isLoading, isFetching, isError } = useOverview()
  const failed = isError && data === undefined
  const totals = totalsOf(runs)
  const summary = data?.summary
  const range = timeLabel(time).toLowerCase()
  const tiles: Tile[] = [
    {
      id: 'tile-runs',
      title: 'Runs',
      info: 'Workflow runs started in the selected time range, across the followed repositories.',
      value: String(totals.runs),
      sub: range,
    },
    {
      id: 'tile-failure',
      title: 'Failure rate',
      info: 'Finished runs that failed or timed out, as a share of all finished runs in the range.',
      value: pct(totals.failureRate, 1),
      sub: totals.failed === 1 ? '1 failed run' : `${totals.failed} failed runs`,
      bad: totals.failed > 0,
    },
    {
      id: 'tile-p50',
      title: 'Median duration',
      info: 'Half of the finished runs complete faster than this.',
      value: duration(totals.p50_s),
      sub: 'p50 of finished runs',
    },
    {
      id: 'tile-queue',
      title: 'Queue time',
      info: 'Median wait between a run being queued and a runner picking it up.',
      value: summary ? duration(summary.queue_p50_s) : dash,
      sub: summary ? 'p50 wait for a runner' : 'not reported by this server',
    },
    {
      id: 'tile-cost',
      title: 'Cost',
      info: 'Estimated billed runner cost of the runs in the range, from list prices.',
      value: summary ? usd(summary.cost_usd) : dash,
      sub: summary ? 'estimated, list price' : 'not reported by this server',
    },
  ]
  const first = useFirstLoad(isLoading || fleet.isLoading, data !== undefined && fleet.data !== undefined)
  const busy = isFetching && currentData === undefined && data !== undefined
  return (
    <div className="tiles">
      {tiles.map((t) => (
        <Cell
          key={t.id}
          id={t.id}
          body="tile"
          busy={busy}
          stale={isError && data !== undefined}
          title={t.title}
          info={t.info}
          data={{ title: t.title, value: t.value, detail: t.sub }}
        >
          {first ? (
            <Skeleton lines={2} />
          ) : (
            <div className="tile">
              <span className={t.bad ? 'tile-value is-bad' : 'tile-value'}>{failed ? dash : t.value}</span>
              <span className="muted tile-sub">{failed ? 'Could not load the overview.' : t.sub}</span>
            </div>
          )}
        </Cell>
      ))}
    </div>
  )
}
