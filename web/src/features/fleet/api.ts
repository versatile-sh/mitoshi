import { api } from '../../api/api'
import { useConfig } from '../../app/config'
import { useTimeRange } from '../../app/range'
import { useScopeRepo } from '../../app/route'
import { useVariables } from '../../app/variables'
import { underWorkflow } from '../../lib/workflow'
import { isRunSummaries } from '../../model/guards'
import { joinLists, scopeRuns } from './derive'
import type { Answer } from './firstRead'
import type { FleetData } from './types'
import { useMemo } from 'react'
import { mapLimit } from '../../lib/mapLimit'
import { useNow } from '../../lib/now'
import { remembered } from '../../lib/remembered'
import type { RunSummary } from '../../model/types'
import { inOrg } from '../../lib/workspace'
import { useActiveOrg, useAllRepos } from '../workspace/org'

const FLEET_CONCURRENCY = 4

export const fleetApi = api.injectEndpoints({
  endpoints: (b) => ({
    fleet: b.query<FleetData, { repos: string[] }>({
      queryFn: async ({ repos }, _api, _extra, baseQuery) => {
        const lists = await mapLimit(repos, FLEET_CONCURRENCY, async (repo) => {
          const { data, error } = await baseQuery({ path: 'runs', params: { repo, limit: 50 } })
          return {
            repo,
            runs: isRunSummaries(data) ? data.filter((r) => r.repo === repo).map(underWorkflow) : null,
            error,
          }
        })
        return joinLists(lists)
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

const MINUTE = 60_000
const NO_RUNS: RunSummary[] = []

const inView = remembered(scopeRuns, (vars, time, now) =>
  JSON.stringify([vars, time, Math.floor(now / MINUTE)]),
)

/** Every run of every followed repository (of the open repository inside a repository scope), filtered by the URL variables and, outside demo mode, the time range. The list is the same object for everybody who asks within a minute. */
export const useFleetRuns = () => {
  const repos = useReposInView()
  const vars = useVariables()
  const time = useTimeRange()
  const { mode } = useConfig()
  const now = useNow(MINUTE)
  const result = useFleetQuery({ repos }, { skip: repos.length === 0 })
  const all = result.data?.runs ?? NO_RUNS
  const runs = useMemo(
    () => inView(all, vars, mode === 'demo' ? null : time, now),
    [all, vars, time, mode, now],
  )
  return { ...result, repos, runs, all, unreachable: result.data?.unreachable ?? [] }
}
