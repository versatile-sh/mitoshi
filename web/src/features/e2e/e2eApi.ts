import { useState } from 'react'
import { api, currentTransport, poll, type RunKey } from '../../api/api'
import { rangeSeconds, timeQuery, useTimeRange, type TimeQuery, type TimeRange } from '../../app/range'
import { resultFilters, type ResultFilter, type ResultFocus, type TestFilter } from '../../app/route'
import { isNotFound, toProblem } from '../../lib/problem'
import { isRecord } from '../../lib/record'
import { useActiveOrg } from '../workspace/org'
import {
  readCauses,
  readFleet,
  readHistory,
  readReport,
  readRunTests,
  readSpecs,
  readSuites,
  readTestDetail,
  readTests,
  readTimeline,
} from './read'
import type {
  E2ECauses,
  E2EFleet,
  E2EHistory,
  E2EMedia,
  E2EReport,
  E2ERunTests,
  E2ESpecs,
  E2ESuites,
  E2ETestDetail,
  E2ETests,
  E2ETimeline,
  Framework,
} from './types'

export type ScopeArg = TimeQuery & ResultFilter & { repo: string; org: string }
/** An order of the tests; every one but `all` holds only the tests that have the figure behind it. */
export type TestSort = 'all' | 'failing' | 'flaky' | 'slowest'

/** What the tests over a time range are asked for: their order, and a file, a text or a band. */
export type TestsArg = ScopeArg & Pick<ResultFocus, 'spec' | 'q' | 'severity'> & { sort: TestSort }

/** Which tests of a run are asked for: of one tool or of all, narrowed by the filters of the page. */
export type RunTestsArg = RunKey & TestFilter & { framework?: Framework | undefined; limit: number }

/** How many rows one page of a list holds. */
export const PAGE_ROWS = 50

/** How the next page of a list is asked for: by the cursor of the last one. */
export const byCursor = {
  initialPageParam: '',
  getNextPageParam: (last: { next: string }): string | undefined => last.next || undefined,
}

export type PageOf<A> = { queryArg: A; pageParam: string }

/** The query of one page of a list. */
export const pageOf = <A extends ScopeArg>({ queryArg, pageParam }: PageOf<A>) => ({
  ...queryArg,
  limit: PAGE_ROWS,
  cursor: pageParam,
})

const narrowing = ['repo', 'until', 'spec', 'q', 'severity', ...resultFilters] as const

/** The answer as the server gave it, or sample data narrowed here, because its files do not know the filters. */
export const inDemo = async <T, A extends ScopeArg & ResultFocus>(
  answer: T,
  page: PageOf<A>,
  narrow: (by: typeof import('./demoFilter')) => (answer: T, asked: A, fleet: E2EFleet) => T,
): Promise<T> => {
  const { queryArg } = page
  if (currentTransport().mode !== 'demo' || narrowing.every((k) => !queryArg[k])) return answer
  const file = await fetch(currentTransport().url({ path: 'e2e', params: { repo: queryArg.repo } }))
  return narrow(await import('./demoFilter'))(answer, pageOf(page), readFleet(await file.json()))
}

export const e2eApi = api.injectEndpoints({
  endpoints: (b) => ({
    e2eReport: b.query<E2EReport, RunKey>({
      query: ({ repo, id, attempt }) => ({ path: 'run/e2e', params: { repo, id, attempt } }),
      transformResponse: (body: unknown) => readReport(body),
      providesTags: ['Live'],
    }),
    e2eCauses: b.query<E2ECauses, RunKey>({
      query: ({ repo, id, attempt }) => ({ path: 'run/e2e/causes', params: { repo, id, attempt } }),
      transformResponse: (body: unknown) => readCauses(body),
      providesTags: ['Live'],
    }),
    e2eRunTests: b.query<E2ERunTests, RunTestsArg>({
      query: (params) => ({ path: 'run/e2e/tests', params: { ...params, sort: 'worst' } }),
      transformResponse: (body: unknown) => readRunTests(body),
      providesTags: ['Live'],
    }),
    e2eTest: b.query<E2ETestDetail, RunKey & { test: string }>({
      query: ({ repo, id, attempt, test }) => ({ path: 'run/e2e/test', params: { repo, id, attempt, test } }),
      transformResponse: (body: unknown) => readTestDetail(body),
    }),
    e2eTimeline: b.query<E2ETimeline, RunKey>({
      query: ({ repo, id, attempt }) => ({ path: 'run/e2e/timeline', params: { repo, id, attempt } }),
      transformResponse: (body: unknown) => readTimeline(body),
      providesTags: ['Live'],
    }),
    e2eFleet: b.infiniteQuery<E2EFleet, ScopeArg & { step?: 'hour' }, string>({
      infiniteQueryOptions: byCursor,
      query: (page) => ({ path: 'e2e', params: pageOf(page) }),
      transformResponse: (body: unknown, _, page) => inDemo(readFleet(body), page, (by) => by.pageOfFleet),
      providesTags: ['Live'],
    }),
    e2eSuites: b.infiniteQuery<E2ESuites, ScopeArg, string>({
      infiniteQueryOptions: byCursor,
      query: (page) => ({ path: 'e2e/suites', params: pageOf(page) }),
      transformResponse: (body: unknown, _, page) => inDemo(readSuites(body), page, (by) => by.narrowSuites),
      providesTags: ['Live'],
    }),
    e2eSpecs: b.infiniteQuery<E2ESpecs, ScopeArg, string>({
      infiniteQueryOptions: byCursor,
      query: (page) => ({ path: 'e2e/specs', params: pageOf(page) }),
      transformResponse: (body: unknown, _, page) => inDemo(readSpecs(body), page, (by) => by.narrowSpecs),
      providesTags: ['Live'],
    }),
    e2eTests: b.infiniteQuery<E2ETests, TestsArg, string>({
      infiniteQueryOptions: byCursor,
      query: (page) => ({ path: 'e2e/tests', params: pageOf(page) }),
      transformResponse: (body: unknown, _, page) => inDemo(readTests(body), page, (by) => by.narrowTests),
      providesTags: ['Live'],
    }),
    e2eHistory: b.query<E2EHistory, { repo: string; test: string }>({
      query: (params) => ({ path: 'e2e/history', params }),
      transformResponse: (body: unknown) => readHistory(body),
      providesTags: ['Live'],
    }),
  }),
})

const { useE2eReportQuery, useE2eTestQuery, useE2eTimelineQuery } = e2eApi

export const {
  useE2eFleetInfiniteQuery,
  useE2eSuitesInfiniteQuery,
  useE2eSpecsInfiniteQuery,
  useE2eTestsInfiniteQuery,
  useE2eHistoryQuery,
  useE2eRunTestsQuery,
  useLazyE2eCausesQuery,
} = e2eApi

/** How often a run is asked again while the server still reads its reports. */
export const READING_POLL_MS = 5000

type Answer = { currentData?: unknown; error?: unknown }

/** True when nothing is stored under what was asked for, also behind a server that says so with a page. */
export const isGone = (error: unknown): boolean =>
  isNotFound(error) || (isRecord(error) && error['originalStatus'] === 404)

/** True while the server still reads the reports of a run from its artifacts, which is a wait and not a failure. */
export const isReading = ({ currentData, error }: Answer): boolean =>
  currentData === undefined && error !== undefined && toProblem(error).code === 'not_ready'

/** Asks again while the server still reads what was asked for; `settle` says when it does. */
export const useReading = () => {
  const [every, setEvery] = useState(0)
  return {
    options: every > 0 ? poll(every) : {},
    settle: <R extends Answer>(result: R, next = 0): R & { reading: boolean } => {
      const reading = isReading(result)
      const wanted = reading ? READING_POLL_MS : next
      if (wanted !== every) setEvery(wanted)
      return { ...result, reading }
    },
  }
}

/** The tests of one run, asked again by itself while the server is `reading` its artifacts, and after an answer as soon as `again` wants it, in milliseconds; 0 waits for the refresh of the page. */
export const useE2EReport = (run: RunKey, again: (report: E2EReport) => number = () => 0) => {
  const { options, settle } = useReading()
  const result = useE2eReportQuery(run, options)
  return settle(result, result.currentData ? again(result.currentData) : 0)
}

/** One test of a run with its attempts; `skip` leaves it unasked for a reader who may not see it. */
export const useE2ETest = (arg: RunKey & { test: string }, skip: boolean) => {
  const { options, settle } = useReading()
  return settle(useE2eTestQuery(arg, { ...options, skip }))
}

/** The lanes of a run; `skip` leaves them unasked when its report has no times. */
export const useE2ETimeline = (run: RunKey, skip: boolean) => {
  const { options, settle } = useReading()
  return settle(useE2eTimelineQuery(run, { ...options, skip }))
}

const HOURLY_UP_TO_S = 172_800

const isShort = (t: TimeRange): boolean =>
  (t.kind === 'preset' ? rangeSeconds[t.preset] : (Date.parse(t.to) - Date.parse(t.from)) / 1000) <=
  HOURLY_UP_TO_S

/** The time range, the organization and the filters a list is asked for; an empty repository means every followed one. */
export const useE2EScope = (repo: string, filters: ResultFilter = {}): ScopeArg => {
  const time = useTimeRange()
  const org = useActiveOrg()
  return {
    repo,
    org: repo ? '' : org,
    ...timeQuery(time),
    ...Object.fromEntries(resultFilters.flatMap((k) => (filters[k] ? [[k, filters[k]]] : []))),
  }
}

/** The runs of a scope with their figures and trend, by the hour for up to two days; sample data is always by the day. */
export const useE2EFleet = (repo: string, filters: ResultFilter = {}) => {
  const scope = useE2EScope(repo, filters)
  const hourly = isShort(useTimeRange()) && currentTransport().mode !== 'demo'
  return { scope, hourly, query: useE2eFleetInfiniteQuery({ ...scope, ...(hourly ? { step: 'hour' } : {}) }) }
}

const DEMO_FILE: Record<E2EMedia['kind'], string> = {
  image: 'screen.webp',
  video: 'recording.webm',
  trace: 'trace.zip',
  replay: 'trace.zip',
  other: 'trace.zip',
}

const demoFile = (repo: string, m: E2EMedia): string => {
  if (repo === 'versatile-sh/web-shop') return `shop/${m.name.replace(/\.png$/, '.webp')}`
  if (m.role) return m.composite ? 'composite.webp' : `${m.role}.webp`
  return m.name === 'full-page.png' ? 'full-page.webp' : DEMO_FILE[m.kind]
}

/** Where the bytes of one media item are served; sample data has its own files for the shop, and one invented file per kind and role for every other run. */
export const mediaUrl = (run: RunKey, m: E2EMedia): string => {
  const transport = currentTransport()
  if (transport.mode === 'demo') return `/demo/media/${demoFile(run.repo, m)}`
  return transport.url({
    path: 'run/e2e/media',
    params: { repo: run.repo, id: run.id, attempt: run.attempt, media: m.id },
  })
}
