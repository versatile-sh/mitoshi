import { useContext, useMemo } from 'react'
import { useConfig } from '../../app/config'
import { href } from '../../app/route'
import { useTimeRange } from '../../app/range'
import { activeCount, useVariables } from '../../app/variables'
import { useNow } from '../../lib/now'
import { shortRepo } from '../../lib/repo'
import { Button, Note, OrgScope, useFirstLoad } from '../../ui'
import { useCost } from '../cost/api'
import { reportUsd } from '../cost/derive'
import { useFleetRuns } from '../fleet/api'
import { useJobsPending } from '../fleet/useJobsPending'
import { bucketsFor, summarize, windowOf } from '../trends/derive'
import { TrendTiles, type TrendTilesProps } from '../trends/TrendTiles'
import { useOverview } from './api'
import { someOf } from './derive'
import { fleetBaseline } from './metrics'

const drill = {
  runs: { to: href({ name: 'runs' }), label: 'Open the runs' },
  failure: { to: href({ name: 'failures' }), label: 'Open the failures' },
  cost: { to: href({ name: 'cost' }), label: 'Open the CI cost' },
  flight: { to: href({ name: 'runs', status: 'running' }), label: 'Open the running runs' },
}

const Unread = ({ repos, onRetry }: { repos: string[]; onRetry: () => void }) => {
  const org = useContext(OrgScope)
  return (
    <Note icon="alert" tone="warn" action={<Button onClick={onRetry}>Try again</Button>}>
      The runs of {someOf(repos.map((r) => shortRepo(r, org)))} could not be read. The figures leave them out.
    </Note>
  )
}

/** What the figures of the range are drawn from, and the repositories they leave out because their runs could not be read. */
export const useTiles = () => {
  const time = useTimeRange()
  const { mode } = useConfig()
  const now = useNow(60_000)
  const vars = useVariables()
  const { all, repos, runs, unreachable, ...fleet } = useFleetRuns()
  const { data, isLoading, isError } = useOverview()
  const { data: cost } = useCost()
  const jobsPending = useJobsPending()
  const totals = activeCount(vars) === 0 ? data?.summary : undefined
  const summary = useMemo(() => summarize(runs), [runs])
  const costUsd = cost ? reportUsd(cost) : null
  const frame = useMemo(() => bucketsFor(runs, time, mode !== 'demo', now), [runs, time, mode, now])
  const previous = useMemo(
    () => (mode === 'demo' ? null : fleetBaseline(all, repos, vars, windowOf(time, now), summary)),
    [mode, all, repos, vars, time, now, summary],
  )
  const loading = useFirstLoad(isLoading || fleet.isLoading, data !== undefined && fleet.data !== undefined)
  const tiles: TrendTilesProps = {
    scope: 'tile',
    runs,
    frame,
    summary: totals
      ? { ...summary, costUsd: costUsd ?? totals.cost_usd, queueP50: totals.queue_p50_s }
      : { ...summary, costUsd: costUsd ?? summary.costUsd },
    previous,
    loading,
    jobsPending,
    stale: isError || fleet.isError,
    fleetTotals: Boolean(totals),
    drill,
  }
  return {
    tiles,
    unreachable,
    failed: fleet.isError && fleet.data === undefined,
    retry: () => void fleet.refetch(),
  }
}

/** The figures of the range over the panels of Home; nothing when no repository could be read. */
export const Tiles = () => {
  const { tiles, unreachable, failed, retry } = useTiles()
  if (failed) return null
  return (
    <>
      {unreachable.length > 0 ? <Unread repos={unreachable} onRetry={retry} /> : null}
      <TrendTiles {...tiles} />
    </>
  )
}
