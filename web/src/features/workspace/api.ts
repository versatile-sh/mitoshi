import { api } from '../../api/api'
import { hydrate } from '../../app/workspaceSlice'
import { bodyOf, readPreferences, type Preferences } from '../../lib/workspace'
import { asRecord, texts } from '../../model/read'

/** The repositories the server follows, and whether it is still asking GitHub which ones there are. */
export type Followed = { repos: string[]; listing: boolean }

/** Reads the repositories out of `GET /api/config`. */
export const readFollowed = (body: unknown): Followed => {
  const v = asRecord(body)
  return { repos: texts(v['repos']), listing: v['listing'] === true }
}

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
    fleetRepos: b.query<Followed, void>({
      query: () => ({ path: 'config' }),
      transformResponse: readFollowed,
      providesTags: ['Live'],
    }),
  }),
})

export const { usePreferencesQuery, useFleetReposQuery } = workspaceApi
export const { savePreferences } = workspaceApi.endpoints
