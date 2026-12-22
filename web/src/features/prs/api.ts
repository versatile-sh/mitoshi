import { api } from '../../api/api'
import {
  OPEN_PRS_LIMIT,
  type PrContext,
  type PrCounts,
  type PrDetail,
  type PrFiles,
  type PrPage,
  type PrRuns,
  type PrSummary,
} from './types'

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
    prsPage: b.query<PrPage, { repo: string; state: string; cursor?: string }>({
      query: ({ repo, state, cursor }) => ({
        path: 'prs/page',
        params: { repo, state, limit: OPEN_PRS_LIMIT, cursor },
      }),
      providesTags: ['Live'],
    }),
    prCounts: b.query<PrCounts, { repo: string }>({
      query: ({ repo }) => ({ path: 'prs/counts', params: { repo } }),
    }),
    pr: b.query<PrDetail, { repo: string; number: number }>({
      query: ({ repo, number }) => ({ path: 'pr', params: { repo, number } }),
      providesTags: ['Live'],
    }),
    prRuns: b.query<PrRuns, { repo: string; number: number }>({
      query: ({ repo, number }) => ({ path: 'pr/runs', params: { repo, number } }),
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

export const {
  usePrsQuery,
  useOpenPrsQuery,
  usePrsPageQuery,
  useLazyPrsPageQuery,
  usePrCountsQuery,
  usePrQuery,
  usePrRunsQuery,
  usePrFilesQuery,
  usePrContextQuery,
} = prsApi
