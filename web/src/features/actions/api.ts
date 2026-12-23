import { api } from '../../api/api'
import type { AppDispatch } from '../../app/store'
import {
  readCapabilities,
  type ActionBody,
  type ActionPath,
  type ActionResult,
  type Capabilities,
} from './types'

const actionsApi = api.injectEndpoints({
  endpoints: (b) => ({
    githubActions: b.query<Capabilities, { repo: string; methods?: boolean }>({
      query: ({ repo, methods }) => ({
        path: 'github/actions',
        params: { repo, methods: methods ? 1 : undefined },
      }),
      transformResponse: (body: unknown) => readCapabilities(body),
    }),
    sendGithubAction: b.mutation<ActionResult, { path: ActionPath; body: ActionBody }>({
      query: ({ path, body }) => ({ path, method: 'POST', body }),
      invalidatesTags: ['Live'],
    }),
  }),
})

export const { useGithubActionsQuery, useSendGithubActionMutation } = actionsApi

/** Reads what this person may do in a repository, unless it is here. */
export const readCaps =
  (repo: string) =>
  (dispatch: AppDispatch): Promise<unknown> =>
    dispatch(
      actionsApi.endpoints.githubActions.initiate({ repo, methods: false }, { subscribe: false }),
    ).unwrap()
