import { api } from '../../api/api'
import { timeQuery, useTimeRange } from '../../app/range'
import { readLogSearch, type LogSearch } from './types'

export const LOG_LIMIT = 1000

type LogsArg = { query: string; since: string; until?: string; limit: number }

const logsApi = api.injectEndpoints({
  endpoints: (b) => ({
    logSearch: b.query<LogSearch, LogsArg>({
      query: ({ query, since, until, limit }) => ({ path: 'logs', params: { query, since, until, limit } }),
      transformResponse: (body: unknown) => readLogSearch(body),
      providesTags: ['Live'],
    }),
  }),
})

export const { useLogSearchQuery } = logsApi

export const useLogs = (query: string) => {
  const time = useTimeRange()
  return useLogSearchQuery({ query, ...timeQuery(time), limit: LOG_LIMIT })
}
