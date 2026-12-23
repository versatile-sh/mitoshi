import { useMemo, useState } from 'react'
import { api, pendingPoll } from '../../api/api'
import { timeQuery, useTimeRange, type TimeRange } from '../../app/range'
import { useScopeRepo } from '../../app/route'
import { useVariables } from '../../app/variables'
import { useActiveOrg } from '../workspace/org'
import { narrowGroups } from './derive'
import { narrowCoverage } from './fleet'
import { readFindings, type FindingsReport } from './types'

type FindingsArg = { since: string; until?: string; org: string; repo?: string }

export const insightsApi = api.injectEndpoints({
  endpoints: (b) => ({
    findings: b.query<FindingsReport, FindingsArg>({
      query: ({ since, until, org, repo }) => ({ path: 'findings', params: { since, until, org, repo } }),
      transformResponse: (body: unknown) => readFindings(body),
      providesTags: ['Live'],
    }),
  }),
})

export const { useFindingsQuery } = insightsApi

/** What the findings of a time range are asked with, those of the open repository alone inside one. */
export const findingsArg = (time: TimeRange, org: string, repo: string | null): FindingsArg => ({
  ...timeQuery(time),
  org,
  ...(repo ? { repo } : {}),
})

/** The findings of the analysed runs in the selected time range: `data` narrowed to the selected repositories and workflows with its coverage, `everywhere` to the workflows alone. An open repository is asked for by name, so none of its runs is left out for another one. */
export const useInsights = () => {
  const time = useTimeRange()
  const vars = useVariables()
  const org = useActiveOrg()
  const scope = useScopeRepo()
  const [pending, setPending] = useState(0)
  const result = useFindingsQuery(findingsArg(time, org, scope), { ...pendingPoll(pending) })
  const answer = result.data
  const reported = (answer?.coverage.pending ?? 0) + (answer?.coverage.comparing ?? 0)
  if (reported !== pending) setPending(reported)
  const data = useMemo(
    () =>
      answer && {
        ...answer,
        groups: narrowGroups(answer.groups, vars),
        coverage: narrowCoverage(answer.coverage, vars.repo),
      },
    [answer, vars],
  )
  const everywhere = useMemo(() => narrowGroups(answer?.groups ?? [], { ...vars, repo: [] }), [answer, vars])
  return {
    data,
    everywhere,
    isLoading: result.isLoading,
    isError: result.isError,
    error: result.error,
    refetch: () => void result.refetch(),
  }
}
