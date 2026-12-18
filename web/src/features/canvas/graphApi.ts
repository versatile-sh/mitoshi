import { api, type RunKey } from '../../api/api'
import { emptyGraph, isPipelineGraph, type PipelineGraph } from './types'

export type GraphKey = RunKey & { rev: number }

const graphApi = api.injectEndpoints({
  endpoints: (b) => ({
    graph: b.query<PipelineGraph, GraphKey>({
      query: ({ repo, id, attempt, rev }) => ({ path: 'run/graph', params: { repo, id, attempt, rev } }),
      serializeQueryArgs: ({ queryArgs: { repo, id, attempt } }) => `graph(${repo}/${id}/${attempt})`,
      forceRefetch: ({ currentArg, previousArg }) => currentArg?.rev !== previousArg?.rev,
      transformResponse: (r: unknown) => (isPipelineGraph(r) ? r : emptyGraph),
    }),
  }),
})

export const { useGraphQuery } = graphApi
