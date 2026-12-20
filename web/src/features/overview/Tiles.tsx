import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { useTimeRange } from '../../app/range'
import { activeCount, useVariables } from '../../app/variables'
import { useNow } from '../../lib/now'
import { Note, useFirstLoad } from '../../ui'
import { useCost } from '../cost/api'
import { reportUsd } from '../cost/derive'
import { useFleetRuns } from '../fleet/api'
import { bucketsFor, summarize, windowOf } from '../trends/derive'
import { TrendTiles } from '../trends/TrendTiles'
import { useOverview } from './api'
import { fleetBaseline } from './metrics'

export const Tiles = () => {
  const time = useTimeRange()
  const { mode } = useConfig()
  const now = useNow(60_000)
  const vars = useVariables()
  const { all, repos, runs, unreachable, ...fleet } = useFleetRuns()
  const { data, isLoading, isError } = useOverview()
  const { data: cost } = useCost()
  const totals = activeCount(vars) === 0 ? data?.summary : undefined
  const summary = useMemo(() => summarize(runs), [runs])
  const costUsd = cost ? reportUsd(cost) : null
  const frame = useMemo(() => bucketsFor(runs, time, mode !== 'demo', now), [runs, time, mode, now])
  const previous = useMemo(
    () => (mode === 'demo' ? null : fleetBaseline(all, repos, vars, windowOf(time, now), summary)),
    [mode, all, repos, vars, time, now, summary],
  )
  const first = useFirstLoad(isLoading || fleet.isLoading, data !== undefined && fleet.data !== undefined)
  return (
    <>
      {unreachable.length > 0 && <Note icon="info">Run data unavailable for {unreachable.join(', ')}.</Note>}
      <TrendTiles
        scope="tile"
        runs={runs}
        frame={frame}
        summary={
          totals
            ? { ...summary, costUsd: costUsd ?? totals.cost_usd, queueP50: totals.queue_p50_s }
            : { ...summary, costUsd: costUsd ?? summary.costUsd }
        }
        previous={previous}
        loading={first}
        stale={isError || fleet.isError}
        fleetTotals={Boolean(totals)}
      />
    </>
  )
}
