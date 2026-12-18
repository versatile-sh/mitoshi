import { api } from '../../api/api'
import { readProviders, type AuthProvider } from './read'

const loginApi = api.injectEndpoints({
  endpoints: (b) => ({
    providers: b.query<AuthProvider[], void>({
      query: () => ({ path: 'auth/providers' }),
      transformResponse: (body: unknown) => readProviders(body),
    }),
  }),
})

export const { useProvidersQuery } = loginApi
