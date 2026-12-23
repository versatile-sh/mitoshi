import { api, type RunKey } from '../../../api/api'
import { readRunGraph, type RunGraph } from './graph'

export type RunGraphArg = RunKey & { jobs: number }

export const graphApi = api.injectEndpoints({
  endpoints: (b) => ({
    runGraph: b.query<RunGraph, RunGraphArg>({
      query: ({ repo, id, attempt }) => ({ path: 'run/graph', params: { repo, id, attempt } }),
      transformResponse: (body: unknown) => readRunGraph(body),
    }),
  }),
})

/** Which jobs of a run wait for which; `jobs` is how many jobs are known, so a job that appears later asks again. */
export const { useRunGraphQuery } = graphApi
