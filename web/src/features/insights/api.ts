import { api } from '../../api/api'
import { isRunView } from '../../model/guards'
import { useFleetRuns } from '../fleet/api'
import { dedupeFindings, pickRuns } from './derive'
import type { InsightData, InsightFinding, RunTarget } from './types'

const insightsApi = api.injectEndpoints({
  endpoints: (b) => ({
    insights: b.query<InsightData, { runs: RunTarget[] }>({
      queryFn: async ({ runs }, _api, _extra, baseQuery) => {
        const views = await Promise.all(
          runs.map(async (r) => {
            const res = await baseQuery({
              path: 'run',
              params: { repo: r.repo, id: r.id, attempt: r.attempt },
            })
            return isRunView(res.data) ? res.data : null
          }),
        )
        const findings: InsightFinding[] = views.flatMap((v) =>
          v === null
            ? []
            : (v.analysis.findings ?? []).map((f) =>
                Object.assign({}, f, { repo: v.run.repo, run_id: v.run.id, attempt: v.run.attempt }),
              ),
        )
        const analysed = new Set(views.flatMap((v) => (v === null ? [] : [`${v.run.repo}#${v.run.id}`])))
        return {
          data: {
            findings: dedupeFindings(findings),
            analysed: analysed.size,
            failed: views.filter((v) => v === null).length,
          },
        }
      },
      providesTags: ['Live'],
    }),
  }),
})

export const { useInsightsQuery } = insightsApi

/** The findings of the most recent analysed runs of the followed repositories. */
export const useInsights = () => {
  const fleet = useFleetRuns()
  const targets = pickRuns(fleet.runs)
  const result = useInsightsQuery({ runs: targets }, { skip: targets.length === 0 })
  return {
    data: result.data,
    targets,
    isLoading: fleet.isLoading || result.isLoading,
    isError: fleet.isError || result.isError,
    error: fleet.error ?? result.error,
    refetch: () => {
      void fleet.refetch()
      if (targets.length > 0) void result.refetch()
    },
  }
}
