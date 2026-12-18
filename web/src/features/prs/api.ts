import { api } from '../../api/api'
import type { PrDetail, PrSummary } from './types'

const prsApi = api.injectEndpoints({
  endpoints: (b) => ({
    prs: b.query<PrSummary[], { repo: string }>({
      query: ({ repo }) => ({ path: 'prs', params: { repo, state: 'all', limit: 100 } }),
      providesTags: ['Live'],
    }),
    pr: b.query<PrDetail, { repo: string; number: number }>({
      query: ({ repo, number }) => ({ path: 'pr', params: { repo, number } }),
      providesTags: ['Live'],
    }),
  }),
})

export const { usePrsQuery, usePrQuery } = prsApi
