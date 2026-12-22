import { api } from '../../api/api'
import { byCursor, inDemo, pageOf, type ScopeArg } from './e2eApi'
import { readErrors, readErrorTests, type E2EErrors, type E2EErrorTests } from './errorStats'

const errorsApi = api.injectEndpoints({
  endpoints: (b) => ({
    e2eErrors: b.infiniteQuery<E2EErrors, ScopeArg, string>({
      infiniteQueryOptions: byCursor,
      query: (page) => ({ path: 'e2e/errors', params: pageOf(page) }),
      transformResponse: (body: unknown, _, page) => inDemo(readErrors(body), page, (by) => by.narrowErrors),
      providesTags: ['Live'],
    }),
    e2eErrorTests: b.infiniteQuery<E2EErrorTests, ScopeArg & { error: string }, string>({
      infiniteQueryOptions: byCursor,
      query: (page) => ({ path: 'e2e/errors/tests', params: pageOf(page) }),
      transformResponse: (body: unknown) => readErrorTests(body),
      providesTags: ['Live'],
    }),
  }),
})

export const { useE2eErrorsInfiniteQuery, useE2eErrorTestsInfiniteQuery } = errorsApi
