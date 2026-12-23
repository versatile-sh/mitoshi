import { api } from '../../api/api'
import { inTurn } from './inTurn'
import { readSettings, type SettingsDoc, type SettingsPatch } from './model'

/** What `/api/settings` and `/api/config` say about this server, and what changes them. */
export const settingsApi = api.injectEndpoints({
  endpoints: (b) => ({
    rawConfig: b.query<unknown, void>({
      query: () => ({ path: 'config' }),
    }),
    settings: b.query<SettingsDoc | null, void>({
      query: () => ({ path: 'settings' }),
      transformResponse: (body: unknown) => readSettings(body),
    }),
    patchSettings: b.mutation<SettingsDoc | null, SettingsPatch>({
      queryFn: async (body, _api, _extra, baseQuery) => {
        const { data, error } = await inTurn(async () =>
          baseQuery({ path: 'settings', method: 'PATCH', body }),
        )
        return error ? { error } : { data: readSettings(data) }
      },
      onQueryStarted: async (patch, { dispatch, queryFulfilled }) => {
        try {
          const { data } = await queryFulfilled
          void dispatch(settingsApi.util.upsertQueryData('settings', undefined, data))
          if (patch.general?.repos) dispatch(api.util.invalidateTags(['Live']))
        } catch {
          return
        }
      },
    }),
    rotateIngestToken: b.mutation<SettingsDoc | null, void>({
      query: () => ({ path: 'settings/ingest-token/rotate', method: 'POST', body: {} }),
      transformResponse: (body: unknown) => readSettings(body),
      onQueryStarted: async (_arg, { dispatch, queryFulfilled }) => {
        try {
          const { data } = await queryFulfilled
          void dispatch(settingsApi.util.upsertQueryData('settings', undefined, data))
        } catch {
          return
        }
      },
    }),
    clearServerCache: b.mutation<unknown, void>({
      query: () => ({ path: 'settings/cache/clear', method: 'POST', body: {} }),
    }),
  }),
})

/** Fetches `/api/config` again, so lists that follow the server configuration pick up a change at once. */
export const refreshRawConfig = (
  dispatch: (action: ReturnType<typeof settingsApi.endpoints.rawConfig.initiate>) => unknown,
): void => {
  void dispatch(settingsApi.endpoints.rawConfig.initiate(undefined, { forceRefetch: true }))
}

export const {
  useRawConfigQuery,
  useSettingsQuery,
  usePatchSettingsMutation,
  useRotateIngestTokenMutation,
  useClearServerCacheMutation,
} = settingsApi
