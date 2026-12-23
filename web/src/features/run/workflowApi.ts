import { api, type RunKey } from '../../api/api'

/** The workflow file of a run at its commit, as `GET /api/run/workflow` serves it. */
export type WorkflowFile = { path: string; sha: string; text: string; truncated: boolean; url?: string }

export const workflowApi = api.injectEndpoints({
  endpoints: (b) => ({
    runWorkflow: b.query<WorkflowFile, RunKey>({
      query: ({ repo, id, attempt }) => ({ path: 'run/workflow', params: { repo, id, attempt } }),
    }),
  }),
})

export const { useRunWorkflowQuery } = workflowApi
