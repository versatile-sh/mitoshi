import { api } from '../../api/api'
import { toProblem } from '../../lib/problem'
import { isPlainRecord } from '../../lib/record'
import { bindingToWire, readAccess, readResolution } from './read'
import type { Access, BindingRow, Resolution, ResolveArgs } from './types'

const accessApi = api.injectEndpoints({
  endpoints: (b) => ({
    access: b.query<Access | null, void>({
      query: () => ({ path: 'admin/access' }),
      transformResponse: (body: unknown) => readAccess(body),
      providesTags: ['Access'],
    }),
    resolve: b.query<Resolution | null, ResolveArgs>({
      query: (a) => ({
        path: 'admin/access/resolve',
        params: {
          provider: a.provider,
          login: a.login,
          email: a.email,
          email_verified: a.emailVerified ? 'true' : undefined,
          group: a.group,
          team: a.team,
          org: a.org,
          repo: a.repo,
        },
      }),
      transformResponse: (body: unknown) => readResolution(body),
    }),
    saveBindings: b.mutation<Access | null, BindingRow[]>({
      query: (rows) => ({
        path: 'admin/access/bindings',
        method: 'PUT',
        body: { bindings: rows.map(bindingToWire) },
      }),
      transformResponse: (body: unknown) => readAccess(body),
      onQueryStarted: async (_rows, { dispatch, queryFulfilled }) => {
        try {
          const { data } = await queryFulfilled
          if (data) void dispatch(accessApi.util.upsertQueryData('access', undefined, data))
        } catch {
          return
        }
      },
      invalidatesTags: (data) => (data ? [] : ['Access']),
    }),
    revokeSessions: b.mutation<number, { login?: string; sub?: string }>({
      query: (who) => ({ path: 'admin/access/revoke', method: 'POST', body: who }),
      transformResponse: (body: unknown) => {
        const n = isPlainRecord(body) ? body['revoked'] : 0
        return typeof n === 'number' ? n : 0
      },
      invalidatesTags: ['Access'],
    }),
  }),
})

export const { useAccessQuery, useResolveQuery, useSaveBindingsMutation, useRevokeSessionsMutation } =
  accessApi

/** True when the server answered 404, which hides an admin endpoint the caller may not use. */
export const isNotFound = (error: unknown): boolean => toProblem(error).status === 404
