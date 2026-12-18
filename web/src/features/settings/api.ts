import { api } from '../../api/api'

const settingsApi = api.injectEndpoints({
  endpoints: (b) => ({
    rawConfig: b.query<unknown, void>({
      query: () => ({ path: 'config' }),
      providesTags: ['Live'],
    }),
  }),
})

export const { useRawConfigQuery } = settingsApi
