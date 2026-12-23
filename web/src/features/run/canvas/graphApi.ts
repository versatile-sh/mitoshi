import { api, type RunKey } from '../../../api/api'
import type { RunView } from '../../../model/types'
import { readRunGraph, type RunGraph } from './graph'

export type RunGraphArg = RunKey & { jobs: number }

/** What the graph of a run is asked with; a job that appears later makes it ask again. */
export const graphArg = ({ run, jobs }: RunView): RunGraphArg => ({
  repo: run.repo,
  id: run.id,
  attempt: run.attempt,
  jobs: (jobs ?? []).length,
})

export const graphApi = api.injectEndpoints({
  endpoints: (b) => ({
    runGraph: b.query<RunGraph, RunGraphArg>({
      query: ({ repo, id, attempt }) => ({ path: 'run/graph', params: { repo, id, attempt } }),
      transformResponse: (body: unknown) => readRunGraph(body),
    }),
  }),
})

/** Which jobs of a run wait for which. */
export const { useRunGraphQuery } = graphApi
