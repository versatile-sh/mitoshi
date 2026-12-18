import { api } from '../../api/api'
import { hydrate } from '../../app/workspaceSlice'
import { bodyOf, readPreferences, type Preferences } from '../../lib/workspace'

const reposOf = (body: unknown): string[] =>
  typeof body === 'object' && body !== null && 'repos' in body && Array.isArray(body.repos)
    ? body.repos.filter((r): r is string => typeof r === 'string')
    : []

const workspaceApi = api.injectEndpoints({
  endpoints: (b) => ({
    preferences: b.query<Preferences | null, void>({
      query: () => ({ path: 'me/preferences' }),
      transformResponse: (body: unknown) => readPreferences(body),
      onQueryStarted: async (_, { dispatch, queryFulfilled }) => {
        const { data } = await queryFulfilled.catch(() => ({ data: null }))
        if (data) dispatch(hydrate(data))
      },
    }),
    savePreferences: b.mutation<Preferences | null, Preferences>({
      query: (prefs) => ({ path: 'me/preferences', method: 'PUT', body: bodyOf(prefs) }),
      transformResponse: (body: unknown) => readPreferences(body),
    }),
    fleetRepos: b.query<string[], void>({
      query: () => ({ path: 'config' }),
      transformResponse: reposOf,
      providesTags: ['Live'],
    }),
  }),
})

export const { usePreferencesQuery, useFleetReposQuery } = workspaceApi
export const { savePreferences } = workspaceApi.endpoints
