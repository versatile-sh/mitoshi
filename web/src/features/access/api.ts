import { api } from '../../api/api'
import { isPlainRecord } from '../../lib/record'
import { erasureCall, readErasure, type ErasureReport, type ErasureRequest } from './erasure'
import { bindingToWire, readAccess, readLinks, readResolution } from './read'
import type { Access, BindingRow, LinkRow, Links, Resolution, ResolveArgs } from './types'

/** The whole list as it should be, and the version of the one it was made from: the server refuses it when somebody else changed the list meanwhile. */
export type SaveLines = { rows: BindingRow[]; version: number }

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
    saveBindings: b.mutation<Access | null, SaveLines>({
      query: ({ rows, version }) => ({
        path: 'admin/access/bindings',
        method: 'PUT',
        body: { bindings: rows.map(bindingToWire), expected_version: version },
      }),
      transformResponse: (body: unknown) => readAccess(body),
      onQueryStarted: async (_lines, { dispatch, queryFulfilled }) => {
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
    links: b.query<Links | null, string>({
      query: (q) => ({ path: 'admin/access/links', params: { q: q || undefined } }),
      transformResponse: (body: unknown) => readLinks(body),
      providesTags: ['Access'],
    }),
    release: b.mutation<unknown, LinkRow>({
      query: ({ login, issuer, sub }) => ({
        path: 'admin/access/release',
        method: 'POST',
        body: { login, issuer, sub },
      }),
      invalidatesTags: ['Access'],
    }),
    erase: b.mutation<ErasureReport | null, ErasureRequest>({
      query: (r) => {
        const { path, body } = erasureCall(r)
        return { path, method: 'POST', body }
      },
      transformResponse: (body: unknown) => readErasure(body),
      invalidatesTags: (_data, _err, r) => (r.dryRun || r.target.scope !== 'user' ? [] : ['Access']),
    }),
  }),
})

export const {
  useAccessQuery,
  useResolveQuery,
  useSaveBindingsMutation,
  useRevokeSessionsMutation,
  useLinksQuery,
  useReleaseMutation,
  useEraseMutation,
} = accessApi
