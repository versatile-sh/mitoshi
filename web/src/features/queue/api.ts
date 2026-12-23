import { api, narrow } from '../../api/api'
import { useNow } from '../../lib/now'
import { getPrefs } from '../../lib/prefs'
import { isQueueReport } from '../../model/guards'
import type { QueueReport } from '../../model/types'
import { readReads, untilRead } from '../performance/reads'
import { usePending, useWindowArg, type WindowArg } from '../performance/useWindow'
import { hasHeat, offsetMinutes, readQueuePlan, type QueuePlan } from './plan'

const queueApi = api.injectEndpoints({
  endpoints: (b) => ({
    queue: b.query<QueueReport, WindowArg>({
      query: (params) => ({ path: 'queue', params }),
      transformResponse: narrow(isQueueReport, 'queue'),
      providesTags: ['Live'],
    }),
    queuePlan: b.query<QueuePlan, WindowArg & { offset: number }>({
      query: ({ offset, ...params }) => ({ path: 'queue/plan', params: { ...params, offset_min: offset } }),
      transformResponse: readQueuePlan,
      providesTags: ['Live'],
    }),
  }),
})

const { useQueueQuery, useQueuePlanQuery } = queueApi

type Read = { reads: { pending: number }; coverage: { pending?: number } }

const leftOf = (answer: Read | undefined): number =>
  (answer?.reads.pending ?? 0) + (answer?.coverage.pending ?? 0)

const noWaitYet = (r: QueueReport): boolean => leftOf(r) > 0 && r.labels.length === 0

const isEmptyPlan = (p: QueuePlan): boolean => p.capacity.length === 0 && !hasHeat(p.heat)

/** The wait and the load of every runner label, of the followed repositories or of one. */
export const useQueue = (repo?: string) => {
  const { options, report } = usePending()
  const result = useQueueQuery(useWindowArg(repo), options)
  report(leftOf(result.data), result.data && readReads(result.data.reads))
  return untilRead(result, noWaitYet, (r) => (r.labels.length === 0 ? readReads(r.reads) : null))
}

/** The wait by hour of the week and with other numbers of runners, of the same jobs as {@link useQueue}. */
export const useQueuePlan = (repo?: string) => {
  const arg = useWindowArg(repo)
  const offset = offsetMinutes(useNow(3_600_000), getPrefs().timezone)
  const { options, report } = usePending()
  const result = useQueuePlanQuery({ ...arg, offset }, options)
  report(leftOf(result.data), result.data?.reads)
  return untilRead(
    result,
    (p) => leftOf(p) > 0 && isEmptyPlan(p),
    (p) => (isEmptyPlan(p) ? p.reads : null),
  )
}
