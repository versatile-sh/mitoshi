import { api } from '../../api/api'
import { readRepoWorkflows, type RepoWorkflow } from './types'

export const workflowsApi = api.injectEndpoints({
  endpoints: (b) => ({
    repoWorkflows: b.query<RepoWorkflow[], { repo: string }>({
      query: ({ repo }) => ({ path: 'repo/workflows', params: { repo } }),
      transformResponse: (body: unknown) => readRepoWorkflows(body),
    }),
  }),
})

export const { useRepoWorkflowsQuery } = workflowsApi
