import { useMemo, useState } from 'react'
import { api, pendingPoll } from '../../api/api'
import { timeQuery, useTimeRange } from '../../app/range'
import { useFleetRuns } from '../fleet/api'
import { useActiveOrg } from '../workspace/org'
import { rowsOf } from './fleetCauses'
import { readFailures, type FailuresReport } from './report'

type FailuresArg = { since: string; until?: string; org: string }

const fleetFailuresApi = api.injectEndpoints({
  endpoints: (b) => ({
    failures: b.query<FailuresReport, FailuresArg>({
      query: (params) => ({ path: 'failures', params }),
      transformResponse: readFailures,
      providesTags: ['Live'],
    }),
  }),
})

const { useFailuresQuery } = fleetFailuresApi

/** The failed runs on screen with what the server already knows of why they failed; it never makes the server read GitHub. */
export const useFleetFailures = () => {
  const fleet = useFleetRuns()
  const time = useTimeRange()
  const org = useActiveOrg()
  const [waiting, setWaiting] = useState(0)
  const answer = useFailuresQuery(
    { ...timeQuery(time), org },
    { skip: fleet.repos.length === 0, ...pendingPoll(waiting) },
  )
  const report = answer.data
  const left = (report?.reading ?? 0) + (report?.pending ?? 0)
  if (left !== waiting) setWaiting(left)
  const rows = useMemo(() => rowsOf(fleet.runs, report), [fleet.runs, report])
  return {
    ...fleet,
    rows,
    reading: Math.min(
      left,
      rows.reduce((n, r) => n + (r.read ? 0 : 1), 0),
    ),
    why: {
      isLoading: answer.isLoading,
      isError: answer.isError && report === undefined,
      error: answer.error,
      refetch: () => void answer.refetch(),
    },
  }
}
