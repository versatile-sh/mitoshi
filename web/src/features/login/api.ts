import { api } from '../../api/api'
import { readProviders, readSignOut, type AuthProvider } from './read'

const loginApi = api.injectEndpoints({
  endpoints: (b) => ({
    providers: b.query<AuthProvider[], void>({
      query: () => ({ path: 'auth/providers' }),
      transformResponse: (body: unknown) => readProviders(body),
    }),
    logout: b.mutation<string | null, void>({
      queryFn: async () => {
        try {
          const res = await fetch('/auth/logout', {
            method: 'POST',
            credentials: 'same-origin',
            headers: { accept: 'application/json' },
          })
          if (!res.ok) return { error: { status: res.status, data: null } }
          return { data: readSignOut(await res.json().catch(() => null)) }
        } catch (error) {
          return { error: { status: 'FETCH_ERROR', error: String(error) } }
        }
      },
    }),
  }),
})

export const { useProvidersQuery, useLogoutMutation } = loginApi
