import { api, currentTransport } from '../../api/api'
import { demoRepos } from '../../api/transport'
import { useConfig } from '../../app/config'
import { timeQuery, useTimeRange, type TimeQuery } from '../../app/range'
import { useScopeRepo } from '../../app/route'
import { matchesRepo, useVariables, type Variables } from '../../app/variables'
import { underWorkflow } from '../../lib/workflow'
import { isRunSummaries } from '../../model/guards'
import { joinLists, scopeRuns } from './derive'
import type { Answer } from './firstRead'
import type { FleetData } from './types'
import { useCallback, useMemo, useState } from 'react'
import { mapLimit } from '../../lib/mapLimit'
import { useNow } from '../../lib/now'
import { remembered } from '../../lib/remembered'
import { useSettled } from '../../lib/settled'
import type { RunSummary } from '../../model/types'
import { inOrg } from '../../lib/workspace'
import type { StatusFilter } from '../runs/filter'
import { useActiveOrg, useAllRepos } from '../workspace/org'
import {
  areWhole,
  firstStep,
  isWhole,
  MOST_RUNS,
  narrowed,
  nextStep,
  readRunsFilters,
  readRunsPage,
  runsFiltersOf,
  runsPageOf,
  type RunsFilters,
  type RunsPage,
} from './runsPage'

const FLEET_CONCURRENCY = 4

/** What a list of runs over the followed repositories is about. The number of these is no part of the request: with one more or one less the answer is another one. */
type RunsAbout = Partial<TimeQuery> & { org: string; followed: number; vars: Variables }

type RunsAsk = RunsAbout & { status: StatusFilter; search: string; limit: number }

type FiltersAsk = { org: string; followed: number; picked: string[]; search: string }

export const fleetApi = api.injectEndpoints({
  endpoints: (b) => ({
    fleet: b.query<FleetData, { repos: string[] }>({
      queryFn: async ({ repos }, _api, _extra, baseQuery) => {
        const lists = await mapLimit(repos, FLEET_CONCURRENCY, async (repo) => {
          const { data, error } = await baseQuery({ path: 'runs', params: { repo, limit: 50 } })
          return {
            repo,
            runs: isRunSummaries(data) ? data.filter((r) => r.repo === repo).map(underWorkflow) : null,
            error,
          }
        })
        return joinLists(lists)
      },
      providesTags: ['Live'],
    }),
  }),
})

const sampleRuns = () => fleetApi.endpoints.fleet.initiate({ repos: demoRepos }, { subscribe: false })

/** The lists over every followed repository that the server puts together. */
export const fleetListsApi = api.injectEndpoints({
  endpoints: (b) => ({
    runsPage: b.query<RunsPage, RunsAsk>({
      queryFn: async (ask, { dispatch }, _extra, baseQuery) => {
        if (currentTransport().mode === 'demo') {
          const { data, error } = await dispatch(sampleRuns())
          if (!data) return { error }
          const read = demoRepos.filter((r) => !data.unreachable.includes(r))
          return { data: runsPageOf(data.runs, read, ask) }
        }
        const { org, since, until, vars, status, search, limit } = ask
        const { data, error } = await baseQuery({
          path: 'fleet/runs',
          params: { org, since, until, ...vars, status: status === 'all' ? '' : status, q: search, limit },
        })
        return error ? { error } : { data: readRunsPage(data) }
      },
      providesTags: ['Live'],
    }),
    runsFilters: b.query<RunsFilters, FiltersAsk>({
      queryFn: async ({ org, picked, search }, { dispatch }, _extra, baseQuery) => {
        if (currentTransport().mode === 'demo') {
          const { data, error } = await dispatch(sampleRuns())
          return data ? { data: runsFiltersOf(data.runs, picked) } : { error }
        }
        const { data, error } = await baseQuery({
          path: 'fleet/options',
          params: { org, repo: picked, q: search },
        })
        return error ? { error } : { data: readRunsFilters(data) }
      },
      providesTags: ['Live'],
    }),
  }),
})

const { useFleetQuery } = fleetApi
const { useRunsPageQuery, useRunsFiltersQuery } = fleetListsApi

/** The followed repositories of the organization the portal is working in. */
export const useRepoList = (): string[] => {
  const all = useAllRepos()
  const org = useActiveOrg()
  return useMemo(() => inOrg(all, org), [all, org])
}

const useReposInView = (): string[] => {
  const followed = useRepoList()
  const scope = useScopeRepo()
  return useMemo(() => (scope ? [scope] : followed), [scope, followed])
}

const useRunsAbout = (): RunsAbout => {
  const org = useActiveOrg()
  const followed = useRepoList().length
  const vars = useVariables()
  const time = useTimeRange()
  const { mode } = useConfig()
  return useMemo(
    () => ({ org, followed, vars, ...(mode === 'demo' ? {} : timeQuery(time)) }),
    [org, followed, vars, time, mode],
  )
}

const everyRun = (about: RunsAbout, limit = firstStep(about.followed)): RunsAsk => ({
  ...about,
  status: 'all',
  search: '',
  limit,
})

const progressOf = (r: {
  startedTimeStamp?: number | undefined
  isFetching: boolean
  currentData?: { runs: readonly unknown[] } | undefined
}) => ({
  started: r.startedTimeStamp,
  fetching: r.isFetching,
  holds: (r.currentData?.runs.length ?? 0) > 0,
})

/** When the runs on screen were asked for, whether newer ones are on their way and whether they hold a run, empty while nothing shows them. With `ahead` the lists that Home draws from are asked for before it shows them. */
export const useFleetProgress = (ahead: boolean): Answer[] => {
  const about = { repos: useReposInView() }
  fleetApi.endpoints.fleet.useQuerySubscription(about, { skip: !ahead || about.repos.length === 0 })
  const lists = fleetApi.endpoints.fleet.useQueryState(about, { selectFromResult: progressOf })
  const page = fleetListsApi.endpoints.runsPage.useQueryState(everyRun(useRunsAbout()), {
    selectFromResult: progressOf,
  })
  return [lists, page].flatMap(({ started, fetching, holds }) =>
    started === undefined ? [] : [{ started, fetching, holds }],
  )
}

const MINUTE = 60_000
const NO_RUNS: RunSummary[] = []

const inView = remembered(scopeRuns, (vars, time, now) =>
  JSON.stringify([vars, time, Math.floor(now / MINUTE)]),
)

/** Every run of every followed repository (of the open repository inside a repository scope), filtered by the URL variables and, outside demo mode, the time range. The list is the same object for everybody who asks within a minute. */
export const useFleetRuns = () => {
  const repos = useReposInView()
  const vars = useVariables()
  const time = useTimeRange()
  const { mode } = useConfig()
  const now = useNow(MINUTE)
  const result = useFleetQuery({ repos }, { skip: repos.length === 0 })
  const all = result.data?.runs ?? NO_RUNS
  const runs = useMemo(
    () => inView(all, vars, mode === 'demo' ? null : time, now),
    [all, vars, time, mode, now],
  )
  return { ...result, repos, runs, all, unreachable: result.data?.unreachable ?? [] }
}

type Shown = { org: string; question: string; page: RunsPage; asked: number }

/** The runs of the followed repositories as one list, narrowed to a status and a search: its beginning, which grows each time `more` is called, and how many runs there are.
 * `beyond` are the ones still to ask for, `asked` the repositories that the filters leave, `covered` those the runs were read for, and `missing` the ones of these that could not be read. `isSwapping` is true while the runs are still those of the choice before. */
export const useRunsPage = (status: StatusFilter, typed: string) => {
  const repos = useRepoList()
  const about = useRunsAbout()
  const { org, followed, vars } = about
  const search = useSettled(typed.trim())
  const question = JSON.stringify([about, status, search])
  const first = firstStep(followed)
  const [grown, setGrown] = useState({ question, limit: first })
  const limit = grown.question === question ? grown.limit : first
  const narrows = status !== 'all' || search !== ''
  const every = useRunsPageQuery(everyRun(about, narrows ? first : limit), { skip: followed === 0 })
  const whole = every.currentData && isWhole(every.currentData) ? every.currentData : null
  const asks = narrows && whole === null
  const some = useRunsPageQuery({ ...about, status, search, limit }, { skip: followed === 0 || !asks })
  const { currentData, isError, error, refetch } = asks ? some : every
  const answer = useMemo(
    () => (whole ? narrowed(whole, status, typed) : currentData),
    [whole, status, typed, currentData],
  )
  const asked = useMemo(() => repos.filter((r) => matchesRepo(r, vars)).length, [repos, vars])
  const [last, setLast] = useState<Shown | null>(null)
  if (answer && (answer !== last?.page || asked !== last.asked || question !== last.question))
    setLast({ org, question, page: answer, asked })
  const failure = isError && answer === undefined ? error : null
  const shown = failure === null && last?.org === org ? last : null
  const page = shown?.page
  const drawn = page?.runs.length ?? 0
  const more = useCallback(() => setGrown({ question, limit: nextStep(drawn) }), [question, drawn])
  return {
    page,
    asked,
    covered: shown?.asked ?? 0,
    missing: shown ? Math.max(0, shown.asked - shown.page.repos) : 0,
    beyond: page ? Math.max(0, Math.min(page.total, MOST_RUNS) - drawn) : 0,
    more,
    isLoading: followed > 0 && page === undefined && !isError,
    isStale: isError && answer !== undefined,
    isSwapping: shown !== null && shown.question !== question,
    failure,
    retry: () => void refetch(),
  }
}

const NO_FILTERS: RunsFilters = readRunsFilters(null)

/** What the filters over the `picked` repositories, or over all while none is, can be set to, asked for while one of them is open: `typed` is what its reader looks for there, null while none is.
 * `prepare` asks before that, for when the reader is about to open one, and `isLooking` says that there may be more than is here. */
export const useRunsFilters = (typed: string | null, picked: string[]) => {
  const org = useActiveOrg()
  const followed = useRepoList().length
  const wanted = typed?.trim() ?? ''
  const search = useSettled(wanted)
  const none = typed === null || followed === 0
  const every = useRunsFiltersQuery({ org, followed, picked, search: '' }, { skip: none })
  const all = every.currentData
  const asks = !none && search !== '' && all !== undefined && !areWhole(all)
  const some = useRunsFiltersQuery({ org, followed, picked, search }, { skip: !asks })
  const prefetch = fleetListsApi.usePrefetch('runsFilters')
  const prepare = useCallback(() => {
    if (followed > 0) void prefetch({ org, followed, picked, search: '' })
  }, [prefetch, org, followed, picked])
  const isAnswered = asks ? some.currentData !== undefined || some.isError : wanted === search
  return {
    ...(some.currentData ?? every.data ?? NO_FILTERS),
    prepare,
    isLooking: !none && !every.isError && (all === undefined || (!areWhole(all) && !isAnswered)),
  }
}
