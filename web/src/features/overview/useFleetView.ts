import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { useTimeRange } from '../../app/range'
import { useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import { useFirstLoad } from '../../ui'
import { useFleetRuns } from '../fleet/api'
import { bucketsFor, summarize, type Frame, type Summary } from '../trends/derive'

/** The runs of the fleet as the panels of the home read them, worked out once for all of them. */
export type FleetView = {
  runs: RunSummary[]
  held: RunSummary[]
  first: boolean
  stale: boolean
  failure: { error: unknown; retry: () => void } | null
  summary: Summary
  frame: Frame
}

export const useFleetView = (): FleetView => {
  const { mode } = useConfig()
  const time = useTimeRange()
  const now = useNow(60_000)
  const { data, runs, all, isLoading, isError, error, refetch } = useFleetRuns()
  const first = useFirstLoad(isLoading, data !== undefined)
  const summary = useMemo(() => summarize(runs), [runs])
  const frame = useMemo(() => bucketsFor(runs, time, mode !== 'demo', now), [runs, time, mode, now])
  return {
    runs,
    held: all,
    first,
    stale: isError && data !== undefined,
    failure: isError && data === undefined ? { error, retry: () => void refetch() } : null,
    summary,
    frame,
  }
}
