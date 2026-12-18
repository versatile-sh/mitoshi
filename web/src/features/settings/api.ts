import { api } from '../../api/api'
import { readSettings, type SettingsDoc, type SettingsPatch } from './model'

const settingsApi = api.injectEndpoints({
  endpoints: (b) => ({
    rawConfig: b.query<unknown, void>({
      query: () => ({ path: 'config' }),
    }),
    settings: b.query<SettingsDoc | null, void>({
      query: () => ({ path: 'settings' }),
      transformResponse: (body: unknown) => readSettings(body),
    }),
    patchSettings: b.mutation<SettingsDoc | null, SettingsPatch>({
      query: (body) => ({ path: 'settings', method: 'PATCH', body }),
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

export const {
  useRawConfigQuery,
  useSettingsQuery,
  usePatchSettingsMutation,
  useRotateIngestTokenMutation,
  useClearServerCacheMutation,
} = settingsApi
