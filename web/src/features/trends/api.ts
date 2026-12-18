import { useMemo } from 'react'
import { api } from '../../api/api'
import { useConfig } from '../../app/config'
import { timeQuery, useTimeRange, type TimeQuery } from '../../app/range'
import { useVariables, type Variables } from '../../app/variables'
import type { RunSummary } from '../../model/types'
import { scopeRuns } from '../fleet/derive'

export const RUN_LIMIT = 200

const none: Variables = { repo: [], workflow: [], branch: [], event: [], actor: [] }

type RepoRunsArg = TimeQuery & { repo: string }

const repoRunsApi = api.injectEndpoints({
  endpoints: (b) => ({
    repoRuns: b.query<RunSummary[], RepoRunsArg>({
      query: ({ repo, since, until }) => ({ path: 'runs', params: { repo, since, until, limit: RUN_LIMIT } }),
      providesTags: ['Live'],
    }),
  }),
})

export const { useRepoRunsQuery } = repoRunsApi

/** Every run the server holds for the repository in the selected time range, narrowed by the URL variables unless `filtered` is off. */
export const useRepoRuns = (repo: string, filtered = true) => {
  const { mode } = useConfig()
  const time = useTimeRange()
  const vars = useVariables()
  const result = useRepoRunsQuery({ repo, ...timeQuery(time) }, { skip: !repo })
  const data = result.data
  const runs = useMemo(
    () =>
      scopeRuns(
        data ?? [],
        filtered ? { ...vars, repo: [repo] } : none,
        mode === 'demo' ? null : time,
        Date.now(),
      ),
    [data, vars, repo, mode, time, filtered],
  )
  return { ...result, runs, held: data?.length ?? 0 }
}
