import { useState } from 'react'
import { api, pendingPoll } from '../../api/api'
import { timeQuery, useTimeRange } from '../../app/range'
import { useVariables } from '../../app/variables'
import { useActiveOrg } from '../workspace/org'
import { narrowGroups } from './derive'
import { readFindings, type FindingsReport } from './types'

type FindingsArg = { since: string; until?: string; org: string }

const insightsApi = api.injectEndpoints({
  endpoints: (b) => ({
    findings: b.query<FindingsReport, FindingsArg>({
      query: ({ since, until, org }) => ({ path: 'findings', params: { since, until, org } }),
      transformResponse: (body: unknown) => readFindings(body),
      providesTags: ['Live'],
    }),
  }),
})

export const { useFindingsQuery } = insightsApi

/** The findings of the analysed runs in the selected time range, narrowed to the selected repositories and workflows. */
export const useInsights = () => {
  const time = useTimeRange()
  const vars = useVariables()
  const org = useActiveOrg()
  const [pending, setPending] = useState(0)
  const result = useFindingsQuery({ ...timeQuery(time), org }, { ...pendingPoll(pending) })
  const reported = result.data?.coverage.pending ?? 0
  if (reported !== pending) setPending(reported)
  return {
    data:
      result.data === undefined
        ? undefined
        : { ...result.data, groups: narrowGroups(result.data.groups, vars) },
    isLoading: result.isLoading,
    isError: result.isError,
    error: result.error,
    refetch: () => void result.refetch(),
  }
}
