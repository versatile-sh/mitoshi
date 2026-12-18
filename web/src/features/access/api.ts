import { api, currentTransport } from '../../api/api'
import { redirectToLogin } from '../login/redirect'
import { toProblem } from '../../lib/problem'
import { isPlainRecord } from '../../lib/record'
import { bindingToWire, readAccess, readResolution } from './read'
import type { Access, BindingRow, Resolution, ResolveArgs } from './types'

type Sent = { data: unknown } | { error: { status: number | 'FETCH_ERROR'; data?: unknown; error?: string } }

const send = async (method: 'PUT' | 'POST', path: string, body: unknown): Promise<Sent> => {
  try {
    const res = await fetch(`api/${path}`, {
      method,
      headers: { 'content-type': 'application/json', accept: 'application/json' },
      body: JSON.stringify(body),
      credentials: 'same-origin',
    })
    const data: unknown = await res.json().catch(() => null)
    if (res.ok) return { data }
    redirectToLogin(res.status, currentTransport().mode)
    return { error: { status: res.status, data } }
  } catch {
    return { error: { status: 'FETCH_ERROR', error: 'network' } }
  }
}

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
      queryFn: async (rows) => {
        const out = await send('PUT', 'admin/access/bindings', { bindings: rows.map(bindingToWire) })
        return 'error' in out ? { error: out.error } : { data: readAccess(out.data) }
      },
      onQueryStarted: async (_rows, { dispatch, queryFulfilled }) => {
        try {
          const { data } = await queryFulfilled
          if (data) void dispatch(accessApi.util.upsertQueryData('access', undefined, data))
        } catch {
          return
        }
      },
      invalidatesTags: ['Access'],
    }),
    revokeSessions: b.mutation<number, { login?: string; sub?: string }>({
      queryFn: async (who) => {
        const out = await send('POST', 'admin/access/revoke', who)
        if ('error' in out) return { error: out.error }
        const n = isPlainRecord(out.data) ? out.data['revoked'] : 0
        return { data: typeof n === 'number' ? n : 0 }
      },
      invalidatesTags: ['Access'],
    }),
  }),
})

export const { useAccessQuery, useResolveQuery, useSaveBindingsMutation, useRevokeSessionsMutation } =
  accessApi

/** True when the server answered 404, which hides an admin endpoint the caller may not use. */
export const isNotFound = (error: unknown): boolean => toProblem(error).status === 404
