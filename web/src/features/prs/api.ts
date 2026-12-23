import { api } from '../../api/api'
import { mapLimit } from '../../lib/mapLimit'
import { joinOpenPrs, type OpenPrs } from './derive'
import {
  CLOSED_PRS_LIMIT,
  OPEN_PRS_LIMIT,
  type PrContext,
  type PrCounts,
  type PrDetail,
  type PrFiles,
  type PrPage,
  type PrRuns,
  type PrSummary,
} from './types'

/** The states that are read in pages. */
export type PagedState = 'open' | 'closed'

type PrKey = { repo: string; number: number }
type FilesArg = PrKey & { head: string }
type PageArg = { repo: string; state: PagedState; cursor?: string }

const COMMIT = /^[0-9a-f]{40}$/

const REPOS_AT_ONCE = 6

const isPrs = (v: unknown): v is PrSummary[] => Array.isArray(v)

/** What the files of a pull request are asked with; the server finds the commit when the page has none. */
export const filesOf = ({ repo, number, head_sha: sha }: PrSummary): FilesArg => ({
  repo,
  number,
  head: COMMIT.test(sha) ? sha : '',
})

/** What the newest pull requests of a repository in one state are asked with. */
export const pageOf = (repo: string, state: PagedState): PageArg => ({ repo, state })

export const prsApi = api.injectEndpoints({
  endpoints: (b) => ({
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
    prsPage: b.query<PrPage, PageArg>({
      query: ({ repo, state, cursor }) => ({
        path: 'prs/page',
        params: { repo, state, limit: state === 'open' ? OPEN_PRS_LIMIT : CLOSED_PRS_LIMIT, cursor },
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

export const {
  useOpenPrsQuery,
  usePrsPageQuery,
  useLazyPrsPageQuery,
  usePrCountsQuery,
  usePrQuery,
  usePrRunsQuery,
  usePrFilesQuery,
  usePrContextQuery,
} = prsApi
