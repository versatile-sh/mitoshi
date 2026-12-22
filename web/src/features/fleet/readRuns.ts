import { api } from '../../api/api'
import { asRecord, num } from '../../model/read'

/** How many runs a request started to read, and how many it left for the next one. */
export type RunsRead = { started: number; left: number }

/** The window and the repositories to read in; `failed` leaves the green runs out. */
export type ReadRunsArg = { since: string; until?: string; org: string; repo?: string; failed?: 'true' }

/** The most runs the server reads at once; a request asks for as many. */
export const READ_AT_ONCE = 10

const readApi = api.injectEndpoints({
  endpoints: (b) => ({
    readRuns: b.mutation<RunsRead, ReadRunsArg>({
      query: (arg) => ({ path: 'runs/read', method: 'POST', params: arg }),
      transformResponse: (body: unknown): RunsRead => {
        const r = asRecord(body)
        return { started: num(r['started']), left: num(r['left']) }
      },
      invalidatesTags: ['Live'],
    }),
  }),
})

export const { useReadRunsMutation } = readApi
