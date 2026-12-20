import { api } from '../../api/api'
import { OPEN_PRS_LIMIT, type PrContext, type PrDetail, type PrFiles, type PrSummary } from './types'

const prsApi = api.injectEndpoints({
  endpoints: (b) => ({
    prs: b.query<PrSummary[], { repo: string }>({
      query: ({ repo }) => ({ path: 'prs', params: { repo, state: 'all', limit: 100 } }),
      providesTags: ['Live'],
    }),
    openPrs: b.query<PrSummary[], { repo: string }>({
      query: ({ repo }) => ({ path: 'prs', params: { repo, state: 'open', limit: OPEN_PRS_LIMIT } }),
      providesTags: ['Live'],
    }),
    pr: b.query<PrDetail, { repo: string; number: number }>({
      query: ({ repo, number }) => ({ path: 'pr', params: { repo, number } }),
      providesTags: ['Live'],
    }),
    prFiles: b.query<PrFiles, { repo: string; number: number; head: string }>({
      query: ({ repo, number, head }) => ({ path: 'pr/files', params: { repo, number, head } }),
    }),
    prContext: b.query<PrContext, { repo: string; number: number }>({
      query: ({ repo, number }) => ({ path: 'pr/context', params: { repo, number } }),
    }),
  }),
})

export const { usePrsQuery, useOpenPrsQuery, usePrQuery, usePrFilesQuery, usePrContextQuery } = prsApi
