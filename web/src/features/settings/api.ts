import { api } from '../../api/api'

const settingsApi = api.injectEndpoints({
  endpoints: (b) => ({
    rawConfig: b.query<unknown, void>({
      query: () => ({ path: 'config' }),
    }),
  }),
})

export const { useRawConfigQuery } = settingsApi
