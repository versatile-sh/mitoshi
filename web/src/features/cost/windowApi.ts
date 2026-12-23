import { api, currentTransport } from '../../api/api'
import { untilRead } from '../performance/reads'
import { usePending, useWindowArg, type WindowArg } from '../performance/useWindow'
import { useActiveOrg } from '../workspace/org'
import { readCostMonth, readCostWindow, type CostMonth, type CostWindow } from './window'

type MonthArg = Pick<WindowArg, 'org' | 'repo' | 'workflow' | 'ref'>

const costWindowApi = api.injectEndpoints({
  endpoints: (b) => ({
    costWindow: b.query<CostWindow, WindowArg>({
      query: (params) => ({ path: 'cost/window', params }),
      transformResponse: readCostWindow,
      providesTags: ['Live'],
    }),
    costMonth: b.query<CostMonth, MonthArg>({
      query: (params) => ({ path: 'cost/month', params }),
      transformResponse: (body: unknown, _, { repo }) => readCostMonth(body, repo),
      providesTags: ['Live'],
    }),
  }),
})

const { useCostWindowQuery, useCostMonthQuery } = costWindowApi

const noCostYet = (w: CostWindow): boolean => w.reads.pending + w.coverage.pending > 0 && w.total === 0

const noMonthYet = (m: CostMonth): boolean => m.reads.pending + m.coverage.pending > 0 && m.soFar === 0

/** What every run of the selected range cost, by day, or those of one repository, workflow and branch type. */
export const useCostWindow = (repo?: string, workflow?: string, ref?: string) => {
  const arg = useWindowArg(repo, workflow, ref)
  const { options, report } = usePending()
  const result = useCostWindowQuery(arg, options)
  const d = result.data
  report(
    (d?.reads.pending ?? 0) + (d?.coverage.pending ?? 0) + (d?.pullReads.pending ?? 0),
    d?.reads,
    d?.pullReads,
  )
  return { ...untilRead(result, noCostYet, (w) => (w.runs === 0 ? w.reads : null)), arg }
}

/** The calendar month so far, its forecast and its budget, or those of one repository. One workflow or branch type has a forecast and no budget. */
export const useCostMonth = (repo?: string, workflow?: string, ref?: string) => {
  const org = useActiveOrg()
  const { options, report } = usePending()
  const result = useCostMonthQuery({ org, repo, workflow, ref }, options)
  const d = result.data
  report((d?.reads.pending ?? 0) + (d?.coverage.pending ?? 0), d?.reads)
  return untilRead(result, noMonthYet, (m) => (m.soFar === 0 ? m.reads : null))
}

/** URL of the CSV of the window: totals, tables and days. */
export const windowCsv = (arg: WindowArg): string =>
  currentTransport().url({ path: 'cost/window', params: { ...arg, format: 'csv' } })
