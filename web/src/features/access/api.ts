import { api } from '../../api/api'
import { toProblem } from '../../lib/problem'
import { readPolicy } from './read'
import type { Policy } from './types'

const accessApi = api.injectEndpoints({
  endpoints: (b) => ({
    policy: b.query<Policy | null, void>({
      query: () => ({ path: 'admin/policy' }),
      transformResponse: (body: unknown) => readPolicy(body),
      providesTags: ['Live'],
    }),
  }),
})

export const { usePolicyQuery } = accessApi

/** True when the server answered 404, which hides an admin endpoint the caller may not use. */
export const isNotFound = (error: unknown): boolean => toProblem(error).status === 404
