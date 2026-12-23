import { useMemo } from 'react'
import { api, currentTransport } from '../../api/api'
import { untilRead } from '../performance/reads'
import { usePending, useWindowArg, type WindowArg } from '../performance/useWindow'
import { pendingOf, readDelivery, type Delivery } from './delivery'
import type { Named } from './named'

export type DeliveryArg = Omit<WindowArg, 'workflow' | 'ref'> & {
  deploy?: string | readonly string[] | undefined
}

const deliveryApi = api.injectEndpoints({
  endpoints: (b) => ({
    delivery: b.query<Delivery, DeliveryArg>({
      query: (params) => ({ path: 'delivery', params }),
      transformResponse: readDelivery,
      providesTags: ['Live'],
    }),
  }),
})

const { useDeliveryQuery } = deliveryApi

const noDeployYet = (d: Delivery): boolean => pendingOf(d) > 0 && d.measured === 0

/** The delivery of every followed repository, or of one; `deploy` is what counts as a deploy of the one, `named` what this browser keeps for all of them. */
export const useDelivery = (repo: string | undefined, deploy: string | undefined, named: Named) => {
  const window = useWindowArg(repo)
  const arg = useMemo<DeliveryArg>(
    () => ({ ...window, deploy: repo ? deploy : Object.entries(named).map(([r, d]) => `${r}=${d}`) }),
    [window, repo, deploy, named],
  )
  const { options, report } = usePending()
  const result = useDeliveryQuery(arg, options)
  const d = result.data
  report((d?.reads.pending ?? 0) + (d?.pullReads.pending ?? 0), d?.reads, d?.pullReads)
  return { ...untilRead(result, noDeployYet, (v) => (v.measured === 0 ? v.reads : null)), arg }
}

/** URL of the CSV of the figures, or of the deploys or the changes of the one repository asked for. */
export const deliveryCsv = (asked: DeliveryArg, table?: 'changes'): string =>
  currentTransport().url({ path: 'delivery', params: { ...asked, table, format: 'csv' } })
