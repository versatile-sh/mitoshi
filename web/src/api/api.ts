import { createApi, fetchBaseQuery, type BaseQueryFn } from '@reduxjs/toolkit/query/react'
import type { RepoSync, RunSummary, RunView, Sample, TrendPoint } from '../model/types'
import { isRepoSyncs, isRunSummaries, isRunView, isSamples, isTrendPoints } from '../model/guards'
import { redirectToLogin } from '../features/login/redirect'
import { readRunTests, type RunTests } from '../features/livetests/types'
import { readRunAttempts, type RunAttempts } from '../features/run/attempts'
import { underWorkflow } from '../lib/workflow'
import { createTransport, type Params, type Transport } from './transport'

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
}

const raw = fetchBaseQuery({ baseUrl: './', headers: { accept: 'application/json' } })

const baseQuery: BaseQueryFn<Arg> = async (arg, api, extra) => {
  const result = await raw(
    {
      url: transport.url(arg),
      method: arg.method ?? 'GET',
      ...(arg.body === undefined ? {} : { body: arg.body }),
    },
    api,
    extra,
  )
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

export const api = createApi({
  reducerPath: 'api',
  baseQuery,
  keepUnusedDataFor: 300,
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
    refresh: b.mutation<RepoSync[], { repos: string[] }>({
      query: ({ repos }) => ({
        path: 'refresh',
        method: 'POST',
        params: { repo: repos.join(',') },
      }),
      invalidatesTags: ['Live'],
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
