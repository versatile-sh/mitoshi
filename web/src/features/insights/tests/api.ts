import { api } from '../../../api/api'
import { timeQuery, useTimeRange, type TimeQuery } from '../../../app/range'
import { useScopeRepo } from '../../../app/route'
import { useVariables } from '../../../app/variables'
import { readTests, type TestsReport } from './types'

type TestsArg = TimeQuery & { repo: string; workflow?: string | undefined; ref?: string | undefined }

const testsApi = api.injectEndpoints({
  endpoints: (b) => ({
    tests: b.query<TestsReport, TestsArg>({
      query: ({ repo, since, until, workflow, ref }) => ({
        path: 'tests',
        params: { repo, since, until, workflow, ref },
      }),
      transformResponse: (body: unknown) => readTests(body),
      providesTags: ['Live'],
    }),
  }),
})

export const { useTestsQuery } = testsApi

const only = (values: string[]): string | undefined => (values.length === 1 ? values[0] : undefined)

/** The per-test ranking of the open repository for the selected range; it reads JUnit artifacts, so it loads on its own. */
export const useTests = () => {
  const repo = useScopeRepo() ?? ''
  const time = useTimeRange()
  const vars = useVariables()
  const result = useTestsQuery(
    { repo, ...timeQuery(time), workflow: only(vars.workflow), ref: only(vars.ref) },
    { skip: !repo, refetchOnMountOrArgChange: 120 },
  )
  return {
    data: result.data,
    isLoading: result.isLoading,
    isError: result.isError,
    error: result.error,
    refetch: () => void result.refetch(),
  }
}
