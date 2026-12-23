import { api, SEEN_LATELY_S } from '../../api/api'
import type { AppDispatch } from '../../app/store'
import { mapLimit } from '../../lib/mapLimit'
import { joinOpenPrs, type OpenPrs } from './derive'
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

type PrKey = { repo: string; number: number }
type FilesArg = PrKey & { head: string }

const COMMIT = /^[0-9a-f]{40}$/

const REPOS_AT_ONCE = 6

const isPrs = (v: unknown): v is PrSummary[] => Array.isArray(v)

/** What the files of a pull request are asked with; the server finds the commit when the page has none. */
export const filesOf = ({ repo, number, head_sha: sha }: PrSummary): FilesArg => ({
  repo,
  number,
  head: COMMIT.test(sha) ? sha : '',
})

const prsApi = api.injectEndpoints({
  endpoints: (b) => ({
    prs: b.query<PrSummary[], { repo: string }>({
      query: ({ repo }) => ({ path: 'prs', params: { repo, state: 'all', limit: 100 } }),
      providesTags: ['Live'],
    }),
    openPrs: b.query<OpenPrs, { repos: string[] }>({
      queryFn: async ({ repos }, _api, _extra, baseQuery) =>
        joinOpenPrs(
          await mapLimit(repos, REPOS_AT_ONCE, async (repo) => {
            const params = { repo, state: 'open', limit: OPEN_PRS_LIMIT }
            const { data, error } = await baseQuery({ path: 'prs', params })
            return { repo, prs: isPrs(data) ? data : null, error }
          }),
        ),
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
    pr: b.query<PrDetail, PrKey>({
      query: ({ repo, number }) => ({ path: 'pr', params: { repo, number } }),
      providesTags: ['Live'],
    }),
    prRuns: b.query<PrRuns, PrKey>({
      query: ({ repo, number }) => ({ path: 'pr/runs', params: { repo, number } }),
      providesTags: ['Live'],
    }),
    prFiles: b.query<PrFiles, FilesArg>({
      query: ({ repo, number, head }) => ({ path: 'pr/files', params: { repo, number, head } }),
    }),
    prContext: b.query<PrContext, PrKey>({
      query: ({ repo, number }) => ({ path: 'pr/context', params: { repo, number } }),
    }),
  }),
})

/** Reads what the other tabs of a pull request show, unless it is here from less than a minute ago. */
export const readTabs =
  (pr: PrSummary) =>
  (dispatch: AppDispatch): void => {
    const lately = { ifOlderThan: SEEN_LATELY_S }
    void dispatch(prsApi.util.prefetch('prRuns', { repo: pr.repo, number: pr.number }, lately))
    void dispatch(prsApi.util.prefetch('prFiles', filesOf(pr), lately))
  }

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
