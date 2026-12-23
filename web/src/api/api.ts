import type { ThunkDispatch, UnknownAction } from '@reduxjs/toolkit'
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
import { again } from '../lib/again'
import { readRunTests, type RunTests } from '../features/livetests/types'
import { readRunAttempts, type RunAttempts } from '../features/run/attempts'
import { howOf, noteAsked, noteEarly, type ReadMode } from '../lib/reads'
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

const HELD_HEADER = 'Mitoshi-Held'

/** What a read ahead ends with when the server has no answer for it at hand. */
export const NOT_HELD = 'NOT_HELD'

const TOO_MANY = 429
const SERVER_ERROR = 500

const cannotAsk = (status: unknown): boolean =>
  typeof status === 'number' && (status === TOO_MANY || status >= SERVER_ERROR)

const baseQuery: BaseQueryFn<Arg> = async (arg, query, extra) => {
  const url = transport.url(arg)
  const asker = transport.mode === 'demo' ? undefined : query.queryCacheKey
  const how = asker ? howOf(query.signal) : (arg.read ?? null)
  if (asker) noteAsked(url.slice(API_ROOT.length), asker)
  const method = arg.method ?? 'GET'
  const ask = (mode: ReadMode | null) =>
    again(
      async () =>
        raw(
          {
            url,
            method,
            ...(arg.body === undefined ? {} : { body: arg.body }),
            ...(mode ? { headers: { 'Mitoshi-Read': mode }, cache: 'no-cache' as const } : {}),
          },
          query,
          extra,
        ),
      (answer) =>
        method === 'GET' &&
        mode !== 'ahead' &&
        answer.error?.status === 'FETCH_ERROR' &&
        !query.signal.aborted,
    )
  let result = await ask(how)
  if (asker && how === 'ahead' && !isShown(query.dispatch, asker)) {
    const isHeld = !result.error && result.meta?.response?.headers.get(HELD_HEADER) !== 'no'
    noteEarly(asker, isHeld)
    return isHeld ? result : { error: { status: NOT_HELD } }
  }
  if (asker) noteEarly(asker, false)
  if (how === 'ahead') result = await ask(null)
  if (asker && how === 'fresh' && cannotAsk(result.error?.status)) result = await ask('held')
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

/** What a refresh asks GitHub for: the runs of `repos`, or of the first one a single run or pull request; with `look`, the number of these lists on the page, only the lists whose time has come, every one of `org` where `repos` names none, and `asked` when a person pressed it. */
export type RefreshArg = {
  repos: readonly string[]
  org?: string | undefined
  run?: Omit<RunKey, 'repo'>
  pull?: number
  look?: number
  asked?: boolean
}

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
    refresh: b.mutation<RepoSync[], RefreshArg>({
      query: ({ repos, org, run, pull, look, asked }) => ({
        path: 'refresh',
        method: transport.mode === 'demo' ? 'GET' : 'POST',
        params: { repo: repos.join(','), org, ...run, pull, look },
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

/** Whether a part of the page on screen waits for the answer of the query `key`. */
const isShown = (dispatch: ThunkDispatch<unknown, unknown, UnknownAction>, key: string): boolean =>
  (dispatch(api.util.getMiddlewareState())?.getSubscriptionCount(key) ?? 0) > 0

export const {
  useRunsQuery,
  useRunQuery,
  useSamplesQuery,
  useSyncQuery,
  useTrendsQuery,
  useRunTestsQuery,
  useRunAttemptsQuery,
} = api
