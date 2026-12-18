import { api } from '../../api/api'
import { useFleetRuns } from '../fleet/api'
import { recentFailures } from '../fleet/derive'
import type { Diagnosis } from '../diagnosis/types'
import type { FailureRun, RunFailures } from './types'

export const DIAGNOSED_RUNS = 8

const isDiagnosis = (v: unknown): v is Diagnosis =>
  typeof v === 'object' && v !== null && 'failures' in v && (v.failures === null || Array.isArray(v.failures))

const failuresApi = api.injectEndpoints({
  endpoints: (b) => ({
    runFailures: b.query<RunFailures[], { runs: FailureRun[] }>({
      queryFn: async ({ runs }, _api, _extra, baseQuery) => {
        const results = await Promise.all(
          runs.map(async (run): Promise<RunFailures | null> => {
            const res = await baseQuery({
              path: 'run/diagnosis',
              params: { repo: run.repo, id: run.id, attempt: run.attempt },
            })
            return isDiagnosis(res.data) ? { run, failures: res.data.failures ?? [] } : null
          }),
        )
        return { data: results.filter((r): r is RunFailures => r !== null) }
      },
      providesTags: ['Live'],
    }),
  }),
})

export const { useRunFailuresQuery } = failuresApi

/** The diagnosed failures of the most recent failing runs, read from `GET /api/run/diagnosis` one run at a time. */
export const useFailureDiagnosis = () => {
  const fleet = useFleetRuns()
  const runs = recentFailures(fleet.runs, DIAGNOSED_RUNS).map((r) => ({
    repo: r.repo,
    id: r.id,
    attempt: r.attempt,
  }))
  const result = useRunFailuresQuery({ runs }, { skip: runs.length === 0 })
  return {
    results: result.data ?? [],
    isLoading: result.isLoading,
    isError: result.isError,
    runs: runs.length,
  }
}
