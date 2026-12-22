import { api } from '../../api/api'
import { useNow } from '../../lib/now'
import { getPrefs } from '../../lib/prefs'
import { untilRead } from '../performance/reads'
import { usePending, useWindowArg, type WindowArg } from '../performance/useWindow'
import { hasHeat, offsetMinutes, readQueuePlan, type QueuePlan } from './plan'

const queuePlanApi = api.injectEndpoints({
  endpoints: (b) => ({
    queuePlan: b.query<QueuePlan, WindowArg & { offset: number }>({
      query: ({ offset, ...params }) => ({ path: 'queue/plan', params: { ...params, offset_min: offset } }),
      transformResponse: readQueuePlan,
      providesTags: ['Live'],
    }),
  }),
})

const { useQueuePlanQuery } = queuePlanApi

/** The wait by hour of the week and with other numbers of runners, of the followed repositories or of one. */
export const useQueuePlan = (repo?: string) => {
  const arg = useWindowArg(repo)
  const offset = offsetMinutes(useNow(3_600_000), getPrefs().timezone)
  const { options, report } = usePending()
  const result = useQueuePlanQuery({ ...arg, offset }, options)
  report((result.data?.reads.pending ?? 0) + (result.data?.coverage.pending ?? 0))
  return untilRead(
    result,
    (p: QueuePlan) => p.reads.pending + p.coverage.pending > 0 && p.capacity.length === 0 && !hasHeat(p.heat),
  )
}
