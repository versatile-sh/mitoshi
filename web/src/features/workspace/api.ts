import { api } from '../../api/api'
import { hydrate } from '../../app/workspaceSlice'
import { readPreferences, type Preferences, type PreferencesBody } from '../../lib/workspace'
import { asRecord, num, str, texts } from '../../model/read'

/** The repositories the server follows, whose come first until the person chooses, how many organizations keep theirs back until their single sign-on lets the token in, how many repositories the limit leaves out, and whether it is still asking GitHub which ones there are. */
export type Followed = {
  repos: string[]
  firstOwner: string
  leftOut: number
  notFollowed: number
  listing: boolean
}

/** Reads the repositories out of `GET /api/config`. */
export const readFollowed = (body: unknown): Followed => {
  const v = asRecord(body)
  return {
    repos: texts(v['repos']),
    firstOwner: str(v['first_owner']),
    leftOut: num(v['left_out']),
    notFollowed: num(v['not_followed']),
    listing: v['listing'] === true,
  }
}

export const workspaceApi = api.injectEndpoints({
  endpoints: (b) => ({
    preferences: b.query<Preferences | null, void>({
      query: () => ({ path: 'me/preferences' }),
      transformResponse: (body: unknown) => readPreferences(body),
      onQueryStarted: async (_, { dispatch, queryFulfilled }) => {
        const { data } = await queryFulfilled.catch(() => ({ data: null }))
        if (data) dispatch(hydrate(data))
      },
    }),
    savePreferences: b.mutation<Preferences | null, PreferencesBody>({
      query: (body) => ({ path: 'me/preferences', method: 'PUT', body }),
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

const SAVING = 'preferences'

/** Sends the preferences of the person. */
export const savePreferences = (body: PreferencesBody) =>
  workspaceApi.endpoints.savePreferences.initiate(body, { track: false, fixedCacheKey: SAVING })

/** The preferences that are on their way, if any: the server keeps what comes last, so the next ones wait for them. */
export const savingPreferences = () => workspaceApi.util.getRunningMutationThunk('savePreferences', SAVING)
