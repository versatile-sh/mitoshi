import { api, pendingPoll } from '../../api/api'
import { timeQuery, useTimeRange } from '../../app/range'
import { useActiveOrg } from '../workspace/org'
import { readLogSearch, type LogSearch } from './types'

export const LOG_LIMIT = 1000

type LogsArg = { query: string; since: string; until?: string; limit: number; org: string }

const logsApi = api.injectEndpoints({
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

/** The lines that match a query in the time range; while `reading` runs are on their way it asks again. */
export const useLogs = (query: string, reading = 0) => {
  const time = useTimeRange()
  const org = useActiveOrg()
  return useLogSearchQuery({ query, ...timeQuery(time), limit: LOG_LIMIT, org }, pendingPoll(reading))
}
