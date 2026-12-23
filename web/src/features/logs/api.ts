import { api, pendingPoll } from '../../api/api'
import { timeQuery, useTimeRange, type TimeRange } from '../../app/range'
import { onPage } from '../../lib/now'
import { useActiveOrg } from '../workspace/org'
import { aroundIn, type LineAt } from './around'
import { readAround, readLogLines, readLogSearch, type LinesAround, type LogSearch } from './types'

export const LOG_LIMIT = 1000

type LogsArg = { query: string; since: string; until?: string; limit: number; org: string }

export const logsApi = api.injectEndpoints({
  endpoints: (b) => ({
    logSearch: b.query<LogSearch, LogsArg>({
      query: ({ query, since, until, limit, org }) => ({
        path: 'logs',
        params: { query, since, until, limit, org },
      }),
      transformResponse: (body: unknown) => readLogSearch(body),
      providesTags: ['Live'],
    }),
    linesAround: b.query<LinesAround, LineAt>({
      query: (params) => ({ path: 'logs/around', params }),
      transformResponse: (body: unknown, _, at) =>
        Array.isArray(body) ? aroundIn(readLogLines(body), at) : readAround(body),
      keepUnusedDataFor: 300,
    }),
  }),
})

export const { useLinesAroundQuery, useLogSearchQuery } = logsApi

/** What the lines of a query are asked with. */
export const logsArg = (query: string, time: TimeRange, org: string): LogsArg => ({
  query,
  ...timeQuery(time),
  limit: LOG_LIMIT,
  org,
})

const useLogsArg = (query: string): LogsArg => logsArg(query, useTimeRange(), useActiveOrg())

/** The lines that match a query in the time range; while `reading` runs are on their way it asks again. Until the lines of a new query are here it hands out the ones before and is `searching`. */
export const useLogs = (query: string, reading = 0) => {
  const { data, currentData, error, isLoading, fulfilledTimeStamp, refetch } = useLogSearchQuery(
    useLogsArg(query),
    pendingPoll(reading),
  )
  const waiting = currentData === undefined
  return {
    data,
    error,
    isLoading,
    refetch,
    readAt: fulfilledTimeStamp === undefined ? undefined : onPage(fulfilledTimeStamp),
    searching: waiting && data !== undefined && error === undefined,
    failed: waiting && error !== undefined,
  }
}
