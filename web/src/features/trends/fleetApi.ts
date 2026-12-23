import { api, currentTransport } from '../../api/api'
import { untilRead } from '../performance/reads'
import { usePending, useWindowArg, type WindowArg } from '../performance/useWindow'
import { readFleetTrends, type FleetTrends } from './fleet'

const fleetTrendsApi = api.injectEndpoints({
  endpoints: (b) => ({
    fleetTrends: b.query<FleetTrends, WindowArg>({
      query: (params) => ({ path: 'trends/fleet', params }),
      transformResponse: readFleetTrends,
      providesTags: ['Live'],
    }),
  }),
})

const { useFleetTrendsQuery } = fleetTrendsApi

const noRunYet = (d: FleetTrends): boolean => d.reads.pending > 0 && d.totals.now.runs === 0

/** The trends of every followed repository, or of one repository or workflow, in the selected range. */
export const useFleetTrends = (repo?: string, workflow?: string) => {
  const arg = useWindowArg(repo, workflow)
  const { options, report } = usePending()
  const result = useFleetTrendsQuery(arg, options)
  report(result.data?.reads.pending ?? 0, result.data?.reads)
  return { ...untilRead(result, noRunYet, (d) => (d.totals.now.runs === 0 ? d.reads : null)), arg }
}

/** URL of the CSV of the figures, or of the changes. */
export const trendsCsv = (arg: WindowArg, table?: 'changes'): string =>
  currentTransport().url({ path: 'trends/fleet', params: { ...arg, table, format: 'csv' } })
