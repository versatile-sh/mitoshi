import {
  buildCreateApi,
  coreModule,
  fetchBaseQuery,
  reactHooksModule,
  type BaseQueryFn,
} from '@reduxjs/toolkit/query/react'
import type { RepoSync, RunSummary, RunView, Sample, TrendPoint } from '../model/types'
import { isRepoSyncs, isRunSummaries, isRunView, isSamples, isTrendPoints } from '../model/guards'
import { redirectToLogin } from '../features/login/redirect'
import { readRunTests, type RunTests } from '../features/livetests/types'
import { readRunAttempts, type RunAttempts } from '../features/run/attempts'
import { howOf, noteAsked, type ReadMode } from '../lib/reads'
import { underWorkflow } from '../lib/workflow'
import { quietHooks } from './quiet'
import { API_ROOT, createTransport, type Params, type Transport } from './transport'

let transport: Transport = createTransport('demo')

export const setTransport = (t: Transport): void => {
  transport = t
}

export const currentTransport = (): Transport => transport

type Arg = {
  path: string
  params?: Params
  method?: 'GET' | 'POST' | 'PATCH' | 'PUT' | 'DELETE'
  body?: unknown
  read?: ReadMode | undefined
}

const raw = fetchBaseQuery({ headers: { accept: 'application/json' } })

const TOO_MANY = 429
const SERVER_ERROR = 500

const cannotAsk = (status: unknown): boolean =>
  typeof status === 'number' && (status === TOO_MANY || status >= SERVER_ERROR)

const baseQuery: BaseQueryFn<Arg> = async (arg, api, extra) => {
  const url = transport.url(arg)
  const asker = transport.mode === 'demo' ? undefined : api.queryCacheKey
  const how = asker ? howOf(api.signal) : (arg.read ?? null)
  if (asker) noteAsked(url.slice(API_ROOT.length), asker)
  const ask = (mode: ReadMode | null) =>
    raw(
      {
        url,
        method: arg.method ?? 'GET',
        ...(arg.body === undefined ? {} : { body: arg.body }),
        ...(mode ? { headers: { 'Mitoshi-Read': mode }, cache: 'no-cache' as const } : {}),
      },
      api,
      extra,
    )
  const first = await ask(how)
  const result = asker && how === 'fresh' && cannotAsk(first.error?.status) ? await ask('held') : first
  if (result.error) redirectToLogin(result.error.status, transport.mode)
  return result
}

export const poll = (ms: number) => ({ pollingInterval: ms, skipPollingIfUnfocused: true as const })

/** How often a report that the server is still filling in from stored and fetched runs is asked again. */
export const PENDING_POLL_MS = 2000

/** The polling option of a report whose `pending` count says the server is still loading runs in the background: every `PENDING_POLL_MS` while it is above zero, else off. */
export const pendingPoll = (pending: number | undefined) =>
  pending && pending > 0 ? poll(PENDING_POLL_MS) : {}

export const narrow =
  <T>(guard: (v: unknown) => v is T, what: string, empty?: () => T) =>
  (body: unknown): T => {
    if (body === null && empty) return empty()
    if (!guard(body)) throw new Error(`Unexpected ${what} payload from the server`)
    return body
  }

const runsOf = narrow(isRunSummaries, 'runs', () => [])

export type RunKey = { repo: string; id: number; attempt: number }

/** For how many seconds a page that is opened again shows what it has without asking the server. */
export const SEEN_LATELY_S = 60

const createApi = buildCreateApi(coreModule(), reactHooksModule({ hooks: quietHooks }))

export const api = createApi({
  reducerPath: 'api',
  baseQuery,
  keepUnusedDataFor: 300,
  refetchOnMountOrArgChange: SEEN_LATELY_S,
  refetchOnReconnect: true,
  tagTypes: ['Live', 'Access', 'Chats', 'Flaky', 'Follows', 'Tokens', 'Accounts'],
  endpoints: (b) => ({
    runs: b.query<RunSummary[], { repo: string }>({
      query: ({ repo }) => ({ path: 'runs', params: { repo, limit: 50 } }),
      providesTags: ['Live'],
      transformResponse: (body: unknown) => runsOf(body).map(underWorkflow),
    }),
    sync: b.query<RepoSync[], { org: string }>({
      query: ({ org }) => ({ path: 'sync', params: { org } }),
      providesTags: ['Live'],
      transformResponse: narrow(isRepoSyncs, 'sync', () => []),
    }),
    refresh: b.mutation<RepoSync[], { repos: string[]; run?: Omit<RunKey, 'repo'>; asked?: boolean }>({
      query: ({ repos, run, asked }) => ({
        path: 'refresh',
        method: transport.mode === 'demo' ? 'GET' : 'POST',
        params: { repo: repos.join(','), ...run },
        read: asked ? 'fresh' : undefined,
      }),
      transformResponse: narrow(isRepoSyncs, 'refresh', () => []),
    }),
    run: b.query<RunView, RunKey>({
      query: ({ repo, id, attempt }) => ({ path: 'run', params: { repo, id, attempt } }),
      providesTags: ['Live'],
      transformResponse: narrow(isRunView, 'run'),
    }),
    samples: b.query<Sample[], RunKey & { job: number }>({
      query: ({ repo, id, attempt, job }) => ({ path: 'run/samples', params: { repo, id, attempt, job } }),
      providesTags: ['Live'],
      transformResponse: narrow(isSamples, 'samples', () => []),
    }),
    runTests: b.query<RunTests, RunKey>({
      query: ({ repo, id, attempt }) => ({ path: 'run/tests', params: { repo, id, attempt } }),
      providesTags: ['Live'],
      transformResponse: (body: unknown) => readRunTests(body),
    }),
    runAttempts: b.query<RunAttempts, { repo: string; id: number }>({
      query: ({ repo, id }) => ({ path: 'run/attempts', params: { repo, id } }),
      providesTags: ['Live'],
      transformResponse: (body: unknown) => readRunAttempts(body),
    }),
    trends: b.query<TrendPoint[], { repo: string; workflow?: string; since?: string; until?: string }>({
      query: ({ repo, workflow, since, until }) => ({
        path: 'trends',
        params: { repo, workflow, since, until, limit: 30 },
      }),
      providesTags: ['Live'],
      transformResponse: narrow(isTrendPoints, 'trends', () => []),
    }),
  }),
})

export const {
  useRunsQuery,
  useRunQuery,
  useSamplesQuery,
  useSyncQuery,
  useTrendsQuery,
  useRunTestsQuery,
  useRunAttemptsQuery,
} = api
