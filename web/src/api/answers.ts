import { useEffect, useEffectEvent, useRef, useSyncExternalStore } from 'react'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import type { AppDispatch, RootState } from '../app/store'
import { lookForVersion } from '../app/version'
import { gather } from '../lib/gather'
import { askersOf, isEarly, readAs, type ReadMode } from '../lib/reads'
import { isRecord } from '../lib/record'
import type { LiveEvent } from '../model/types'
import { api, currentTransport } from './api'
import { openStream } from './stream'

/** What the server says of an answer it gave: the checks behind it are done at `at`, and `changed` asks to read it again. */
export type Told = { address: string; at: string | null; changed: boolean }

type Thunk<T> = (dispatch: AppDispatch, getState: () => RootState) => T
type ByName = {
  endpoints: Readonly<
    Record<
      string,
      | { initiate: (arg: unknown, how: { subscribe: false; forceRefetch: true }) => Thunk<unknown> }
      | undefined
    >
  >
  util: {
    getRunningQueryThunk: (name: string, arg: unknown) => Thunk<PromiseLike<unknown> | undefined>
    updateQueryData: (name: string, arg: unknown, change: (draft: unknown) => void) => Thunk<unknown>
    removeQueryData: (name: string, arg: unknown, when: { onlyIfUnused: true }) => Thunk<boolean>
  }
}

const TOLD_MS = 300
const OPEN_AFTER_MS = 300
const AWAY_MS = 45_000

/** The answer whose `at` is the clock its times are counted from, and not the age of what was read. */
const OWN_CLOCK = 'run'

const isByName = (a: unknown): a is ByName => isRecord(a) && isRecord(a['endpoints']) && isRecord(a['util'])

const untyped: unknown = api
const byName = isByName(untyped) ? untyped : null

/** Reads the data of an `answer` event; null for anything else. */
export const readTold = (e: LiveEvent): Told | null => {
  if (e.type !== 'answer' || !isRecord(e.data) || typeof e.data['path'] !== 'string') return null
  const { path, at, changed } = e.data
  return { address: path, at: typeof at === 'string' ? at : null, changed: changed === true }
}

type Asked = { name: string; arg: unknown; data: unknown }

const askedOf = (state: RootState, key: string): Asked | null => {
  const q = state.api.queries[key]
  return q?.endpointName ? { name: q.endpointName, arg: q.originalArgs, data: q.data } : null
}

const landed =
  (key: string): Thunk<Promise<Asked | null>> =>
  async (dispatch, getState) => {
    const q = askedOf(getState(), key)
    if (q && byName) await dispatch(byName.util.getRunningQueryThunk(q.name, q.arg))
    return askedOf(getState(), key)
  }

/** Asks for the answer of the query `key` again in the way of `how`, after the request for it that is on its way. */
export const askAgain =
  (key: string, how: ReadMode | null): Thunk<Promise<void>> =>
  async (dispatch) => {
    const q = await dispatch(landed(key))
    const endpoint = q ? byName?.endpoints[q.name] : undefined
    if (q && endpoint)
      readAs(how, () => dispatch(endpoint.initiate(q.arg, { subscribe: false, forceRefetch: true })))
  }

/** Forgets that the query `name` was asked with `arg`, unless a page shows its answer. */
export const forget =
  (name: string, arg: unknown): Thunk<void> =>
  (dispatch) => {
    if (byName) dispatch(byName.util.removeQueryData(name, arg, { onlyIfUnused: true }))
  }

const confirm =
  (key: string, at: string | null): Thunk<Promise<void>> =>
  async (dispatch) => {
    const q = await dispatch(landed(key))
    if (!byName || !q || !isRecord(q.data) || !q.data['reading']) return
    dispatch(
      byName.util.updateQueryData(q.name, q.arg, (draft) => {
        if (!isRecord(draft)) return
        delete draft['reading']
        if (at !== null && q.name !== OWN_CLOCK) draft['at'] = at
      }),
    )
  }

/** Reads again the answers that changed, from what the server holds by now, and gives those that did not their new age. One that nobody opened yet may still cost nothing. */
export const takeTold =
  (all: readonly Told[]): Thunk<void> =>
  (dispatch) => {
    const changed = new Set<string>()
    const same = new Map<string, string | null>()
    for (const told of all)
      for (const key of askersOf(told.address))
        if (told.changed) changed.add(key)
        else same.set(key, told.at)
    for (const key of changed) void dispatch(askAgain(key, isEarly(key) ? 'ahead' : 'held'))
    for (const [key, at] of same) if (!changed.has(key)) void dispatch(confirm(key, at))
  }

/** Reads again what is on screen: with `fresh` from GitHub, else from the server, which then also forgets the live data of the pages before. */
export const readAgain =
  (how: 'fresh' | null = null): Thunk<void> =>
  (dispatch, getState) => {
    const seen = dispatch(api.util.getMiddlewareState())
    const state = getState()
    const live = new Set<string>(
      how ? [] : api.util.selectInvalidatedBy(state, ['Live']).map((q) => q.queryCacheKey),
    )
    if (!how) dispatch(api.util.invalidateTags(['Live']))
    for (const key of Object.keys(state.api.queries))
      if (!live.has(key) && (seen?.getSubscriptionCount(key) ?? 0) > 0) void dispatch(askAgain(key, how))
  }

/** Reads the live answers on screen again at once from the server, without those read less than `within` ms ago; those of the pages before stay as they are. */
export const readShown =
  (within = 0): Thunk<void> =>
  (dispatch, getState) => {
    const seen = dispatch(api.util.getMiddlewareState())
    const state = getState()
    const before = Date.now() - within
    for (const { queryCacheKey: key } of api.util.selectInvalidatedBy(state, ['Live']))
      if (
        (seen?.getSubscriptionCount(key) ?? 0) > 0 &&
        (state.api.queries[key]?.fulfilledTimeStamp ?? 0) <= before
      )
        void dispatch(askAgain(key, null))
  }

/** Takes what every stream tells besides the data of its page: a change of the followed runs, and the answers that were checked, a few times a second at most. An answer that the stream `brings` itself is not read again. `take` is false for anything else. */
export const hearNews = (
  dispatch: AppDispatch,
  brings: (address: string) => boolean = () => false,
): { take: (e: LiveEvent) => boolean; stop: () => void } => {
  const told = gather<Told>(TOLD_MS, (all) => dispatch(takeTold(all)))
  const take = (e: LiveEvent): boolean => {
    if (e.type === 'follows') {
      dispatch(api.util.invalidateTags(['Follows']))
      return true
    }
    const one = readTold(e)
    if (one) told.add(brings(one.address) ? { ...one, changed: false } : one)
    return one !== null
  }
  return { take, stop: () => told.stop() }
}

const onVisibility = (listen: () => void): (() => void) => {
  document.addEventListener('visibilitychange', listen)
  return () => document.removeEventListener('visibilitychange', listen)
}

const isVisible = (): boolean => !document.hidden

/** Hears what the server says of the answers this page got, on a stream of its own where the page follows neither the runs of a repository nor one run. */
export const useAnswers = (): void => {
  const dispatch = useAppDispatch()
  const visible = useSyncExternalStore(onVisibility, isVisible)
  const follows = useAppSelector((s) => s.ui.live.at !== null && s.ui.live.state !== 'static')
  const url = currentTransport().stream({ answers: 'true' })
  const deafSince = useRef<number | null>(null)
  const catchUp = useEffectEvent(() => {
    const since = deafSince.current
    deafSince.current = null
    if (since !== null && Date.now() - since > AWAY_MS) dispatch(readAgain())
  })
  useEffect(
    function hearOfAnswers() {
      if (url === null || follows) return undefined
      if (!visible) {
        deafSince.current ??= Date.now()
        return undefined
      }
      catchUp()
      const news = hearNews(dispatch)
      let close = () => {}
      const timer = setTimeout(() => {
        close = openStream(url, {
          onEvent: (e) => void news.take(e),
          onReconnect: () => {
            dispatch(readAgain())
            void lookForVersion()
          },
        })
      }, OPEN_AFTER_MS)
      return () => {
        clearTimeout(timer)
        close()
        news.stop()
      }
    },
    [dispatch, url, follows, visible],
  )
}
