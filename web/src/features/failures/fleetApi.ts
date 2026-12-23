import { useMemo, useState } from 'react'
import { api, pendingPoll } from '../../api/api'
import { timeQuery, useTimeRange, type TimeRange } from '../../app/range'
import { matchesRepo, useVariables } from '../../app/variables'
import { useFleetRuns, useRepoList } from '../fleet/api'
import { useActiveOrg } from '../workspace/org'
import { rowsOf } from './fleetCauses'
import { readFailures, type FailuresReport } from './report'

type FailuresArg = { since: string; until?: string; org: string }

export const fleetFailuresApi = api.injectEndpoints({
  endpoints: (b) => ({
    failures: b.query<FailuresReport, FailuresArg>({
      query: (params) => ({ path: 'failures', params }),
      transformResponse: readFailures,
      providesTags: ['Live'],
    }),
  }),
})

const { useFailuresQuery } = fleetFailuresApi

/** What the report of why runs failed is asked with. */
export const failuresArg = (time: TimeRange, org: string): FailuresArg => ({ ...timeQuery(time), org })

const useFailuresReport = (skip: boolean) => {
  const time = useTimeRange()
  const org = useActiveOrg()
  const [waiting, setWaiting] = useState(0)
  const answer = useFailuresQuery(failuresArg(time, org), { skip, ...pendingPoll(waiting) })
  const left = (answer.data?.reading ?? 0) + (answer.data?.pending ?? 0)
  if (left !== waiting) setWaiting(left)
  return { answer, report: answer.data, left }
}

/** The failed runs on screen with what the server already knows of why they failed; it never makes the server read GitHub. */
export const useFleetFailures = () => {
  const fleet = useFleetRuns()
  const { answer, report, left } = useFailuresReport(fleet.repos.length === 0)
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

/** How many failed runs of the picked repositories were read, so that their logs are here, and how many are on their way. */
export const useFailedReads = (): { total: number; read: number; reading: number } => {
  const repos = useRepoList()
  const vars = useVariables()
  const { report, left } = useFailuresReport(repos.length === 0)
  const runs = (report?.runs ?? []).filter((r) => matchesRepo(r.repo, vars))
  const read = runs.filter((r) => r.read).length
  return { total: runs.length, read, reading: Math.min(left, runs.length - read) }
}
