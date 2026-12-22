import { api, currentTransport } from '../../api/api'
import { untilRead } from '../performance/reads'
import { usePending, useWindowArg, type WindowArg } from '../performance/useWindow'
import { useActiveOrg } from '../workspace/org'
import { readCostMonth, readCostWindow, type CostMonth, type CostWindow } from './window'

const costWindowApi = api.injectEndpoints({
  endpoints: (b) => ({
    costWindow: b.query<CostWindow, WindowArg>({
      query: (params) => ({ path: 'cost/window', params }),
      transformResponse: readCostWindow,
      providesTags: ['Live'],
    }),
    costMonth: b.query<CostMonth, { org: string }>({
      query: (params) => ({ path: 'cost/month', params }),
      transformResponse: readCostMonth,
      providesTags: ['Live'],
    }),
  }),
})

const { useCostWindowQuery, useCostMonthQuery } = costWindowApi

const noCostYet = (w: CostWindow): boolean => w.reads.pending + w.coverage.pending > 0 && w.total === 0

const noMonthYet = (m: CostMonth): boolean => m.reads.pending + m.coverage.pending > 0 && m.soFar === 0

/** What every run of the selected range cost, by day. */
export const useCostWindow = () => {
  const arg = useWindowArg()
  const { options, report } = usePending()
  const result = useCostWindowQuery(arg, options)
  const d = result.data
  report((d?.reads.pending ?? 0) + (d?.coverage.pending ?? 0) + (d?.pullReads.pending ?? 0))
  return { ...untilRead(result, noCostYet), arg }
}

/** The calendar month so far, its forecast and its budget. */
export const useCostMonth = () => {
  const org = useActiveOrg()
  const { options, report } = usePending()
  const result = useCostMonthQuery({ org }, options)
  report((result.data?.reads.pending ?? 0) + (result.data?.coverage.pending ?? 0))
  return untilRead(result, noMonthYet)
}

/** URL of the CSV of the window: totals, tables and days. */
export const windowCsv = (arg: WindowArg): string =>
  currentTransport().url({ path: 'cost/window', params: { ...arg, format: 'csv' } })
