import { useMemo } from 'react'
import { api, currentTransport } from '../../api/api'
import { untilRead } from '../performance/reads'
import { usePending, useWindowArg, type WindowArg } from '../performance/useWindow'
import { readDelivery, type Delivery } from './delivery'
import type { Named } from './named'

export type DeliveryArg = { window: WindowArg & { deploy?: string | undefined }; deploy: string[] }

const deliveryApi = api.injectEndpoints({
  endpoints: (b) => ({
    delivery: b.query<Delivery, DeliveryArg>({
      query: ({ window, deploy }) => ({ path: 'delivery', params: window, many: { deploy } }),
      transformResponse: readDelivery,
      providesTags: ['Live'],
    }),
  }),
})

const { useDeliveryQuery } = deliveryApi

/** The delivery of every followed repository, or of one; `deploy` is what counts as a deploy of the one, `named` what this browser keeps for all of them. */
export const useDelivery = (repo: string | undefined, deploy: string | undefined, named: Named) => {
  const window = useWindowArg(repo)
  const arg = useMemo<DeliveryArg>(
    () =>
      repo
        ? { window: { ...window, ...(deploy ? { deploy } : {}) }, deploy: [] }
        : { window, deploy: Object.entries(named).map(([r, d]) => `${r}=${d}`) },
    [window, repo, deploy, named],
  )
  const { options, report } = usePending()
  const result = useDeliveryQuery(arg, options)
  report((result.data?.reads.pending ?? 0) + (result.data?.pullReads.pending ?? 0))
  return { ...untilRead(result, (d: Delivery) => d.reads.pending > 0 && d.measured === 0), arg }
}

/** URL of the CSV of the figures, or of the deploys or the changes of the one repository asked for. */
export const deliveryCsv = ({ window, deploy }: DeliveryArg, table?: 'changes'): string =>
  currentTransport().url({ path: 'delivery', params: { ...window, table, format: 'csv' }, many: { deploy } })
