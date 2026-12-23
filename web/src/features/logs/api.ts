import { api, pendingPoll } from '../../api/api'
import { timeQuery, useTimeRange, type TimeRange } from '../../app/range'
import { useActiveOrg } from '../workspace/org'
import { readLogSearch, type LogSearch } from './types'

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
  }),
})

export const { useLogSearchQuery } = logsApi

/** What the lines of a query are asked with. */
export const logsArg = (query: string, time: TimeRange, org: string): LogsArg => ({
  query,
  ...timeQuery(time),
  limit: LOG_LIMIT,
  org,
})

const useLogsArg = (query: string): LogsArg => logsArg(query, useTimeRange(), useActiveOrg())

/** The lines that match a query in the time range; while `reading` runs are on their way it asks again. */
export const useLogs = (query: string, reading = 0) => {
  const answer = useLogSearchQuery(useLogsArg(query), pendingPoll(reading))
  return { ...answer, readAt: answer.fulfilledTimeStamp }
}

/** Whether the lines of a query are read again behind the ones on screen. */
export const useLogsAsking = (query: string): boolean =>
  logsApi.endpoints.logSearch.useQueryState(useLogsArg(query), {
    selectFromResult: (r) => ({ asking: r.isFetching && r.data !== undefined }),
  }).asking
