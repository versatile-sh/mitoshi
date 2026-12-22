import { useState } from 'react'
import { api, pendingPoll } from '../../api/api'
import { timeQuery, useTimeRange, type TimeQuery } from '../../app/range'
import { useVariables } from '../../app/variables'
import { useActiveOrg } from '../workspace/org'
import { readFlaky, readFlakyHistory, type FlakyHistory, type FlakyReport } from './types'

type FlakyArg = TimeQuery & {
  repo: string
  org: string
  workflow?: string | undefined
  ref?: string | undefined
}
type HistoryArg = TimeQuery & { repo: string; suite: string; name: string }
/** A test to set aside; `until` is the first day on which its failures count again, null for no end. */
export type QuarantineArg = {
  repo: string
  suite: string
  name: string
  file?: string
  stack?: string
  reason?: string
  until: string | null
}

const flakyApi = api.injectEndpoints({
  endpoints: (b) => ({
    flaky: b.query<FlakyReport, FlakyArg>({
      query: ({ repo, org, since, until, workflow, ref }) => ({
        path: 'flaky',
        params: { repo, org, since, until, workflow, ref },
      }),
      transformResponse: (body: unknown) => readFlaky(body),
      providesTags: ['Live', 'Flaky'],
    }),
    flakyHistory: b.query<FlakyHistory, HistoryArg>({
      query: ({ repo, suite, name, since, until }) => ({
        path: 'flaky/history',
        params: { repo, suite, name, since, until },
      }),
      transformResponse: (body: unknown) => readFlakyHistory(body),
      providesTags: ['Flaky'],
    }),
    quarantine: b.mutation<null, QuarantineArg>({
      query: (body) => ({ path: 'flaky/quarantine', method: 'PUT', body }),
      transformResponse: () => null,
      invalidatesTags: ['Flaky', 'Live'],
    }),
    unquarantine: b.mutation<null, Pick<QuarantineArg, 'repo' | 'suite' | 'name'>>({
      query: (body) => ({ path: 'flaky/quarantine', method: 'DELETE', body }),
      transformResponse: () => null,
      invalidatesTags: ['Flaky', 'Live'],
    }),
  }),
})

export const { useFlakyQuery, useFlakyHistoryQuery, useQuarantineMutation, useUnquarantineMutation } =
  flakyApi

const only = (values: string[]): string | undefined => (values.length === 1 ? values[0] : undefined)

/** The flaky ranking of one repository, or of the active organization when `repo` is empty; it reads JUnit artifacts, so it loads on its own. */
export const useFlaky = (repo: string) => {
  const time = useTimeRange()
  const vars = useVariables()
  const org = useActiveOrg()
  const [pending, setPending] = useState(0)
  const result = useFlakyQuery(
    { repo, org: repo ? '' : org, ...timeQuery(time), workflow: only(vars.workflow), ref: only(vars.ref) },
    { refetchOnMountOrArgChange: 120, ...pendingPoll(pending) },
  )
  const reported = result.data?.coverage.pending ?? 0
  if (reported !== pending) setPending(reported)
  return {
    data: result.data,
    isLoading: result.isLoading,
    isError: result.isError,
    error: result.error,
    refetch: () => void result.refetch(),
  }
}
