import { createApi, fetchBaseQuery, type BaseQueryFn } from '@reduxjs/toolkit/query/react'
import type { RunSummary, RunView, Sample, TrendPoint } from '../model/types'
import { redirectToLogin } from '../features/login/redirect'
import { createTransport, type Transport } from './transport'

let transport: Transport = createTransport('demo')

export const setTransport = (t: Transport): void => {
  transport = t
}

export const currentTransport = (): Transport => transport

type Arg = {
  path: string
  params?: Record<string, string | number | undefined>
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

export type RunKey = { repo: string; id: number; attempt: number }

export const api = createApi({
  reducerPath: 'api',
  baseQuery,
  keepUnusedDataFor: 300,
  refetchOnReconnect: true,
  tagTypes: ['Live', 'Access'],
  endpoints: (b) => ({
    runs: b.query<RunSummary[], { repo: string }>({
      query: ({ repo }) => ({ path: 'runs', params: { repo, limit: 50 } }),
      providesTags: ['Live'],
    }),
    run: b.query<RunView, RunKey>({
      query: ({ repo, id, attempt }) => ({ path: 'run', params: { repo, id, attempt } }),
    }),
    samples: b.query<Sample[], RunKey & { job: number }>({
      query: ({ repo, id, attempt, job }) => ({ path: 'run/samples', params: { repo, id, attempt, job } }),
    }),
    trends: b.query<TrendPoint[], { repo: string; workflow?: string; since?: string; until?: string }>({
      query: ({ repo, workflow, since, until }) => ({
        path: 'trends',
        params: { repo, workflow, since, until, limit: 30 },
      }),
      providesTags: ['Live'],
    }),
  }),
})

export const { useRunsQuery, useRunQuery, useSamplesQuery, useTrendsQuery } = api
