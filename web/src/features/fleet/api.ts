import { api } from '../../api/api'
import { useConfig } from '../../app/config'
import { useTimeRange } from '../../app/range'
import { useScopeRepo } from '../../app/route'
import { useVariables } from '../../app/variables'
import { isRunSummaries } from '../../model/guards'
import { newestFirst, scopeRuns } from './derive'
import type { Answer } from './firstRead'
import type { FleetData } from './types'
import { useMemo } from 'react'
import { mapLimit } from '../../lib/mapLimit'
import { useNow } from '../../lib/now'
import { inOrg } from '../../lib/workspace'
import { useActiveOrg, useAllRepos } from '../workspace/org'

const FLEET_CONCURRENCY = 4

const fleetApi = api.injectEndpoints({
  endpoints: (b) => ({
    fleet: b.query<FleetData, { repos: string[] }>({
      queryFn: async ({ repos }, _api, _extra, baseQuery) => {
        const lists = await mapLimit(repos, FLEET_CONCURRENCY, async (repo) => {
          const res = await baseQuery({ path: 'runs', params: { repo, limit: 50 } })
          return { repo, runs: isRunSummaries(res.data) ? res.data.filter((r) => r.repo === repo) : null }
        })
        const runs = newestFirst(lists.flatMap((l) => l.runs ?? []))
        const unreachable = lists.filter((l) => l.runs === null).map((l) => l.repo)
        return { data: { runs, unreachable } }
      },
      providesTags: ['Live'],
    }),
  }),
})

export const { useFleetQuery } = fleetApi

/** The followed repositories of the organization the portal is working in. */
export const useRepoList = (): string[] => {
  const all = useAllRepos()
  const org = useActiveOrg()
  return useMemo(() => inOrg(all, org), [all, org])
}

const useReposInView = (): string[] => {
  const followed = useRepoList()
  const scope = useScopeRepo()
  return useMemo(() => (scope ? [scope] : followed), [scope, followed])
}

/** When the lists of runs on screen were asked for and whether newer ones are on their way, null while nothing shows them. */
export const useFleetProgress = (): Answer | null => {
  const { started, fetching } = fleetApi.endpoints.fleet.useQueryState(
    { repos: useReposInView() },
    { selectFromResult: (r) => ({ started: r.startedTimeStamp, fetching: r.isFetching }) },
  )
  return started === undefined ? null : { started, fetching }
}

/** Every run of every followed repository (of the open repository inside a repository scope), filtered by the URL variables and, outside demo mode, the time range. */
export const useFleetRuns = () => {
  const repos = useReposInView()
  const vars = useVariables()
  const time = useTimeRange()
  const { mode } = useConfig()
  const now = useNow(60_000)
  const result = useFleetQuery({ repos }, { skip: repos.length === 0 })
  const all = result.data?.runs
  const runs = useMemo(
    () => scopeRuns(all ?? [], vars, mode === 'demo' ? null : time, now),
    [all, vars, time, mode, now],
  )
  return { ...result, repos, runs, all: all ?? [], unreachable: result.data?.unreachable ?? [] }
}
