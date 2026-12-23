import { useCallback, useEffect, useEffectEvent, useMemo, useRef, useSyncExternalStore } from 'react'
import { QueryStatus } from '@reduxjs/toolkit/query'
import { readAgain, readShown } from '../api/answers'
import { api, type RefreshArg, type RunKey } from '../api/api'
import { isTold } from '../api/stream'
import { useRepoList } from '../features/fleet/api'
import { isLocalRepo } from '../features/fleet/derive'
import { githubStatus } from '../features/onboarding/api'
import { createExternalStore } from '../lib/externalStore'
import { pageTime } from '../lib/now'
import { paced } from '../lib/paced'
import { getPrefs } from '../lib/prefs'
import { ownerOf } from '../lib/repo'
import type { AppConfig, RepoSync } from '../model/types'
import { place, shared } from './address'
import { useConfig } from './config'
import { useAppDispatch, useAppStore } from './hooks'
import { heldRepos } from './pageFilters'
import { refreshLock, settle } from './refreshLock'
import { routeOf, useRouteFact, type Route } from './route'
import type { AppDispatch, RootState } from './store'
import { replaceSearch, useSearch } from './urlState'

export const refreshIntervals = ['off', '5s', '10s', '30s', '1m'] as const
export type Refresh = (typeof refreshIntervals)[number]

const PARAM = 'refresh'

export const refreshMs: Record<Refresh, number> = {
  off: 0,
  '5s': 5000,
  '10s': 10_000,
  '30s': 30_000,
  '1m': 60_000,
}

export const refreshLabel: Record<Refresh, string> = {
  off: 'Off',
  '5s': '5s',
  '10s': '10s',
  '30s': '30s',
  '1m': '1m',
}

export const isRefresh = (v: unknown): v is Refresh => refreshIntervals.some((r) => r === v)

export const readRefresh = (search: string, fallback: Refresh): Refresh => {
  const v = new URLSearchParams(search).get(PARAM)
  if (isRefresh(v)) return v
  const stored = getPrefs().refresh
  return isRefresh(stored) ? stored : fallback
}

export const setRefresh = (r: Refresh): void => replaceSearch((q) => q.set(PARAM, r))

export const useRefresh = (fallback: Refresh): Refresh => readRefresh(useSearch(), fallback)

/** Auto refresh starts off in demo and on a local server that reads GitHub on demand, else every minute. */
export const defaultRefresh = (config: Pick<AppConfig, 'mode' | 'sync'>): Refresh =>
  config.mode === 'demo' || config.sync === 'on-demand' ? 'off' : '1m'

/** True when the server reads GitHub only when asked, so a timer-driven read is the person's choice. */
export const isOnDemand = (config: Pick<AppConfig, 'sync'>): boolean => config.sync === 'on-demand'

/** The most repositories the server syncs in one call. */
export const SYNC_BATCH = 25

/** The repositories a refresh reads from GitHub: the ones a page is `held` to, else every followed one in view. */
export const refreshScope = (held: readonly string[], followed: readonly string[]): string[] =>
  (held.length > 0 ? held : followed).filter((r) => !isLocalRepo(r))

const inGroups = (repos: readonly string[]): string[][] =>
  Array.from({ length: Math.ceil(repos.length / SYNC_BATCH) }, (_, i) =>
    repos.slice(i * SYNC_BATCH, (i + 1) * SYNC_BATCH),
  )

/** The calls of one refresh: every repository in groups the server accepts, after one with no repository, which looks for new ones, unless the page is held to some. */
export const refreshCalls = (held: readonly string[], followed: readonly string[]): string[][] => {
  const groups = inGroups(refreshScope(held, followed))
  return held.length > 0 ? groups : [[], ...groups]
}

/** One call of a refresh: the repositories whose runs are listed again, or the one run that is read again. */
export type RefreshCall = string[] | RunKey

/** The calls of one refresh of the page at `route` under the filters in `common`, for the piece it shows only: its run on the page of a run, no list on that of a pull request, else what `refreshCalls` says. */
export const callsOf = (route: Route, common: string, followed: readonly string[]): RefreshCall[] => {
  if (route.name === 'pr') return []
  if (route.name !== 'run') return refreshCalls(heldRepos(route, common), followed)
  const { repo, id, attempt } = route
  return isLocalRepo(repo) ? [] : [{ repo, id, attempt }]
}

type Refreshing = { done: Promise<void>; asked: boolean }

let inFlight: Refreshing | null = null

/** Has a server that reads GitHub on demand make `calls` one after the other, and reads the page again after each; other servers are just read again. A person who `asked` gets every answer on screen from GitHub, a timer what the server has. */
export const syncAndRefetch = (
  dispatch: AppDispatch,
  config: Pick<AppConfig, 'sync'>,
  calls: readonly RefreshCall[],
  asked = false,
): Promise<void> => {
  const refetch = () => dispatch(readShown())
  const last = asked ? () => dispatch(readAgain('fresh')) : refetch
  if (config.sync === undefined) {
    last()
    return Promise.resolve()
  }
  if (inFlight && (inFlight.asked || !asked)) return inFlight.done
  const step = async (call: RefreshCall, i: number): Promise<void> => {
    const arg = Array.isArray(call)
      ? { repos: call, asked }
      : { repos: [call.repo], run: { id: call.id, attempt: call.attempt }, asked }
    await dispatch(api.endpoints.refresh.initiate(arg))
    if (i < calls.length - 1) refetch()
  }
  const done = calls
    .reduce<Promise<void>>(
      (before, call, i) => before.then(() => step(call, i)),
      inFlight?.done ?? Promise.resolve(),
    )
    .then(last)
    .finally(() => {
      if (inFlight?.done === done) inFlight = null
    })
  inFlight = { done, asked }
  return done
}

/** Says what a refresh of the page on screen has to ask the server for, read at the moment it is asked. */
const useRefreshCalls = (): (() => RefreshCall[]) => {
  const followed = useRepoList()
  return useCallback(() => callsOf(routeOf(place()), shared(), followed), [followed])
}

/** Syncs the repositories in view and refetches on the chosen interval, pausing while the tab is hidden; a fleet larger than one call takes its groups in turn. */
export const useRefreshTimer = (): void => {
  const dispatch = useAppDispatch()
  const config = useConfig()
  const interval = useRefresh(defaultRefresh(config))
  const callsNow = useRefreshCalls()
  const turn = useRef(0)
  useEffect(() => {
    const ms = refreshMs[interval]
    if (ms === 0) return undefined
    const timer = setInterval(() => {
      if (document.hidden) return
      const calls = callsNow()
      const groups = calls.filter((c) => !Array.isArray(c) || c.length > 0)
      const group = groups[turn.current % Math.max(groups.length, 1)]
      turn.current += 1
      void syncAndRefetch(dispatch, config, group ? [group] : calls)
    }, ms)
    return () => clearInterval(timer)
  }, [interval, dispatch, config, callsNow])
}

const AWAY_MS = 3000
const BACK_MS = 30_000

/** Looks whether GitHub answers again, and then has the server read from it what is on screen; answers after how many ms to look the next time. */
export const lookForGithub =
  (config: Pick<AppConfig, 'sync'>, calls: () => RefreshCall[]) =>
  async (dispatch: AppDispatch): Promise<number> => {
    const { data } = await dispatch(
      githubStatus.initiate(undefined, { subscribe: false, forceRefetch: true }),
    )
    if (!data?.connected) return AWAY_MS
    await syncAndRefetch(dispatch, config, calls(), true)
    return BACK_MS
  }

/** Keeps trying while GitHub gives this machine no answer, or refuses its token, so that the page fills in by itself once it is back. Only the shell mounts it. */
export const useKeepTrying = (lost: boolean): void => {
  const dispatch = useAppDispatch()
  const config = useConfig()
  const callsNow = useRefreshCalls()
  const look = useEffectEvent(() => dispatch(lookForGithub(config, callsNow)))
  const wanted = lost && config.mode === 'local'
  useEffect(
    function tryUntilItAnswers() {
      return wanted ? paced(() => look(), AWAY_MS) : undefined
    },
    [wanted],
  )
}

/** The interval of a poll that reads GitHub: on a local on-demand server only the auto-refresh the person picked, else `base`. */
export const useLivePollMs = (base: number): number => {
  const config = useConfig()
  const interval = useRefresh(defaultRefresh(config))
  return isOnDemand(config) ? refreshMs[interval] : base
}

/** How often what is open and goes on is read where GitHub is read on demand and the server names no pace; most of those reads come back unchanged and cost nothing. */
const OPEN_MS = 15_000
/** How old an answer on screen may get while the stream of the page is open and told nothing about it: a minute, and longer where the server wants to be asked rarely. */
const untoldMs = (next: number): number => Math.max(60_000, next * 6)
const LONGEST_S = 3600
const NOTED_MS = 30_000

const useWhileOpen = (open: boolean, read: () => Promise<number> | void): void => {
  const config = useConfig()
  const alone = useRefresh(defaultRefresh(config)) === 'off'
  const wanted = open && alone && isOnDemand(config)
  useEffect(
    function readWhileItGoesOn() {
      return wanted ? paced(read, OPEN_MS) : undefined
    },
    [wanted, read],
  )
}

const soonest = (syncs: readonly RepoSync[]): number => {
  const next = Math.min(...syncs.map((s) => s.next_s || Infinity))
  return Number.isFinite(next) ? Math.min(Math.max(next, 1), LONGEST_S) * 1000 : OPEN_MS
}

/** The last look of an open run or pull request at GitHub, noted twice a minute at most. */
export const lastLook = createExternalStore<{ repo: string; at: number } | null>(null)

const noteLook = (repo: string, at: number): void =>
  lastLook.update((last) => (last?.repo === repo && at - last.at < NOTED_MS ? last : { repo, at }))

/** Has the server look at one run or one pull request and answers after how many ms it wants to be asked again. What changed comes on the stream of the page; the rest is read once a minute, and all of it at once where no stream is open. */
export const lookAt =
  (repo: string, what: Pick<RefreshArg, 'run' | 'pull'>) =>
  async (dispatch: AppDispatch): Promise<number> => {
    const { data } = await dispatch(api.endpoints.refresh.initiate({ repos: [repo], ...what }))
    const next = soonest(data ?? [])
    if (data) noteLook(repo, pageTime())
    dispatch(readShown(isTold() ? untoldMs(next) : 0))
    return next
  }

/** Keeps an open run that goes on current on a server that reads GitHub on demand: that run alone, in the pace the server names, while its tab is on screen, unless the person picked an interval for the whole page. */
export const useOpenRun = ({ repo, id, attempt }: RunKey, goesOn: boolean): void => {
  const dispatch = useAppDispatch()
  const read = useCallback(
    () => dispatch(lookAt(repo, { run: { id, attempt } })),
    [dispatch, repo, id, attempt],
  )
  useWhileOpen(goesOn && !isLocalRepo(repo), read)
}

/** Keeps a pull request that is open, or whose checks go on, current in the same way. */
export const useOpenPull = (repo: string, number: number, open: boolean): void => {
  const dispatch = useAppDispatch()
  const read = useCallback(() => dispatch(lookAt(repo, { pull: number })), [dispatch, repo, number])
  useWhileOpen(open && !isLocalRepo(repo), read)
}

/** Whether the page at `route` lists the newest runs of what it is about. */
export const listsRuns = (route: Route): boolean =>
  route.name === 'repo'
    ? route.tab === 'overview' || route.tab === 'runs'
    : route.name === 'overview' || route.name === 'repos' || route.name === 'runs'

/** The repositories of `busy` whose running runs only the menu counts, since the page at `route` does not list them under the filters in `common`. */
export const countedOnly = (route: Route, common: string, busy: readonly string[]): string[] => {
  if (!listsRuns(route)) return [...busy]
  const held = heldRepos(route, common)
  return held.length > 0 ? busy.filter((r) => !held.includes(r)) : []
}

const inOneCall = (repos: readonly string[]): Pick<RefreshArg, 'repos' | 'org'> => {
  if (repos.length <= SYNC_BATCH) return { repos }
  const org = ownerOf(repos[0] ?? '')
  return { repos: [], org: repos.every((r) => ownerOf(r) === org) ? org : undefined }
}

/** Has the server list the runs of `repos` again where their time has come, and answers after how many ms it wants to be asked again; the new rows come on the stream of the page. `shown` is how many of the lists are on screen: with 0 the page only counts what goes on, which the server reads once a minute. However many they are, it is one call: more than it can name are all those of their organization. */
export const lookAtLists =
  (repos: readonly string[], shown = repos.length) =>
  async (dispatch: AppDispatch): Promise<number> => {
    const { data } = await dispatch(api.endpoints.refresh.initiate({ ...inOneCall(repos), look: shown }))
    if (!isTold()) dispatch(readShown())
    return soonest(data ?? [])
  }

/** Keeps the lists of runs on the page current in the same way. Only the shell mounts it. */
export const useOpenLists = (): void => {
  const dispatch = useAppDispatch()
  const followed = useRepoList()
  const common = useSearch()
  const shown = useRouteFact((r) =>
    listsRuns(r) ? refreshScope(heldRepos(r, common), followed).join(' ') : '',
  )
  const read = useCallback(() => dispatch(lookAtLists(shown.split(' '))), [dispatch, shown])
  useWhileOpen(shown !== '', read)
}

/** Keeps the numbers of the menu current, once a minute, while a run of `repos` goes on that the page itself does not list. */
export const useCountedLists = (repos: readonly { repo: string; running: number }[]): void => {
  const dispatch = useAppDispatch()
  const busy = useMemo(
    () => repos.filter((r) => r.running > 0 && !isLocalRepo(r.repo)).map((r) => r.repo),
    [repos],
  )
  const common = useSearch()
  const counted = useRouteFact((r) => countedOnly(r, common, busy).join(' '))
  const read = useCallback(() => dispatch(lookAtLists(counted.split(' '), 0)), [dispatch, counted])
  useWhileOpen(counted !== '', read)
}

const pendingKeys = (s: RootState): ReadonlySet<string> =>
  new Set(
    Object.entries(s.api.queries)
      .filter(([, q]) => q?.status === QueryStatus.pending)
      .map(([key]) => key),
  )

/** A click refresh: GitHub is asked for what is on screen, and a click while the previous one settles is ignored (capped, see refreshLock). */
export const useRefreshNow = (): (() => void) => {
  const dispatch = useAppDispatch()
  const store = useAppStore()
  const config = useConfig()
  const callsNow = useRefreshCalls()
  return useCallback(() => {
    let synced: Promise<void> = Promise.resolve()
    refreshLock.run(
      () => {
        synced = syncAndRefetch(dispatch, config, callsNow(), true)
      },
      () => synced.then(() => settle(() => pendingKeys(store.getState()))),
    )
  }, [dispatch, store, config, callsNow])
}

/** True only while a click refresh is settling; background polling never shows as busy. */
export const useRefreshBusy = (): boolean =>
  useSyncExternalStore(refreshLock.subscribe, refreshLock.isBusy, refreshLock.isBusy)
