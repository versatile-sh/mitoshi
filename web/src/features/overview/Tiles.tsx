import { timeLabel, useTimeRange } from '../../app/range'
import { duration, pct, plural, usd } from '../../lib/format'
import { Stat, useFirstLoad } from '../../ui'
import { totalsOf } from '../fleet/derive'
import { useFleetRuns } from '../fleet/api'
import { CiStats } from '../trends/CiStats'
import { useOverview } from './api'
import { StatGrid } from './StatGrid'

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
  const { data, isLoading, isError } = useOverview()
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
      sub: plural(totals.failed, 'failed run'),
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
  return (
    <StatGrid>
      {tiles.map((t) => (
        <Stat
          key={t.id}
          id={t.id}
          title={t.title}
          info={t.info}
          value={first || failed ? dash : t.value}
          tone={t.bad ? 'danger' : 'neutral'}
          sub={failed ? 'Could not load the overview.' : t.sub}
          stale={isError && data !== undefined}
          menu={{ data: { title: t.title, value: t.value, detail: t.sub } }}
        />
      ))}
      <CiStats runs={runs} loading={first || failed} idPrefix="tile" stale={isError && data !== undefined} />
    </StatGrid>
  )
}
