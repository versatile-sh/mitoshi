import { QueryStatus } from '@reduxjs/toolkit/query'
import { useCallback, useEffect, useEffectEvent, useRef, useState } from 'react'
import { useAppStore } from '../app/hooks'
import type { AppDispatch, AppStore, RootState } from '../app/store'
import { savesData, whenIdle } from '../lib/idle'
import { readAs } from '../lib/reads'
import { currentTransport } from './api'

type Answer<T> = { isUninitialized: boolean; data?: T | undefined }

/** A query that a tab asks when it opens, to be asked before that. With a `tab` the server may have to ask GitHub for the answer: while the browser is idle only an answer that is at hand is taken, and an ordinary request is sent once somebody is about to open that tab. One that is `costly` asks GitHub once for each job, or downloads, so that its ordinary request waits for the click. */
export type Ahead<T = unknown> = {
  id: string
  answer: (state: RootState) => Answer<T>
  ask: (dispatch: AppDispatch) => PromiseLike<{ isError: boolean }>
  tab: string | null
  costly: boolean
}

type Endpoint<Arg, T> = {
  name: string
  select: (arg: Arg) => (state: RootState) => Answer<T>
  initiate: (
    arg: Arg,
    how: { subscribe: false },
  ) => (
    dispatch: AppDispatch,
    getState: () => RootState,
    extra: undefined,
  ) => PromiseLike<{ isError: boolean }>
}

/** The query of `endpoint` with the argument that the tab asks it with; without a `tab`, the server answers it without a request to GitHub. */
export const ahead = <Arg, T>(
  endpoint: Endpoint<Arg, T>,
  arg: Arg,
  { tab = null, costly = false }: { tab?: string | null; costly?: boolean } = {},
): Ahead<T> => ({
  id: `${endpoint.name} ${JSON.stringify(arg)}`,
  answer: endpoint.select(arg),
  ask: (dispatch) => dispatch(endpoint.initiate(arg, { subscribe: false })),
  tab,
  costly,
})

/** What the tabs of a page ask for, as far as the answers that are here tell. */
export type Needed = (state: RootState) => readonly Ahead[]

/** Names the tabs that somebody is about to open: under the pointer, beside the one with the focus, or `pressed`. */
export type Aim = (tabs: readonly string[], pressed?: boolean) => void

/** A pointer that only crosses the tabs is on none of them for this long. */
export const AIM_MS = 65

/** The same for the rows of a list: they lie on the way of the pointer, which slows down on the last ones. */
export const ROW_AIM_MS = 150

/** How many answers are read together while the browser is idle; a browser opens six connections, and a click needs one. */
export const AT_ONCE = 3

/** How long an answer that went away with a refresh is not read ahead again, and how long one that the server did not have. */
export const AGAIN_AFTER_MS = { gone: 15_000, refused: 300_000 }

/** The `tabs` of a strip from the open one outwards, and the one after it before the one in front of it. */
export const nearest = (tabs: readonly string[], open: string): string[] => {
  const at = tabs.indexOf(open)
  const far = (tab: string): number => {
    const steps = tabs.indexOf(tab) - at
    return steps < 0 ? -2 * steps : 2 * steps - 1
  }
  return tabs.toSorted((a, b) => far(a) - far(b))
}

/** What outlives a change of what a page needs: its tabs, the nearest first, and from when on a query may be read ahead again. */
export type Kept = { near?: () => readonly string[]; from?: Map<string, number> }

const waits = (state: RootState): boolean =>
  Object.values(state.api.queries).some((q) => q?.status === QueryStatus.pending)

/** Asks for what is `needed` and not here while the window is on screen. When the page has all it shows and the browser is idle, a few answers at a time are taken from what the server has at hand, those of the nearest tabs first. The rest is asked for once each time somebody aims at its tab. */
export const keepAhead = (
  store: AppStore,
  needed: Needed,
  { near = () => [], from = new Map() }: Kept = {},
): { aim: Aim; leave: () => void } => {
  const taken = new Set<string>()
  let aimed: readonly string[] = []
  let stop: (() => void) | null = null
  let isReading = false
  let isLeft = false
  let still: ReturnType<typeof setTimeout> | undefined

  const missing = (): Ahead[] => {
    const state = store.getState()
    return needed(state).filter((a) => a.answer(state).isUninitialized)
  }
  const early = (all: readonly Ahead[]): Ahead[] => {
    if (savesData()) return []
    const isSample = currentTransport().mode === 'demo'
    return all.filter((a) => (a.tab === null || !isSample) && (from.get(a.id) ?? 0) <= Date.now())
  }
  const inOrder = (all: readonly Ahead[]): Ahead[] => {
    const tabs = near()
    const place = ({ tab }: Ahead): number =>
      tab === null ? -1 : tabs.includes(tab) ? tabs.indexOf(tab) : tabs.length
    return all.toSorted((a, b) => place(a) - place(b))
  }
  const read = async (a: Ahead): Promise<void> => {
    if (a.tab !== null) from.set(a.id, Date.now() + AGAIN_AFTER_MS.gone)
    const { isError } = await readAs(a.tab === null ? 'held' : 'ahead', () => a.ask(store.dispatch))
    if (isError) from.set(a.id, Date.now() + AGAIN_AFTER_MS.refused)
  }
  const readSome = async (): Promise<void> => {
    stop = null
    if (document.hidden || waits(store.getState())) return
    isReading = true
    await Promise.all(inOrder(early(missing())).slice(0, AT_ONCE).map(read))
    isReading = false
    look()
  }
  const look = (): void => {
    if (document.hidden || isLeft) return
    const all = missing()
    for (const a of all) {
      if (a.tab === null || a.costly || !aimed.includes(a.tab) || taken.has(a.id)) continue
      taken.add(a.id)
      void a.ask(store.dispatch)
    }
    if (!stop && !isReading && early(all).length > 0) stop = whenIdle(() => void readSome())
  }
  const aim: Aim = (tabs, pressed = false) => {
    const take = (): void => {
      aimed = tabs
      taken.clear()
      look()
    }
    clearTimeout(still)
    if (pressed) take()
    else if (tabs.length > 0) still = setTimeout(take, AIM_MS)
  }

  const unsubscribe = store.subscribe(look)
  document.addEventListener('visibilitychange', look)
  look()
  return {
    aim,
    leave: () => {
      isLeft = true
      unsubscribe()
      document.removeEventListener('visibilitychange', look)
      clearTimeout(still)
      stop?.()
    },
  }
}

/** Names the row under the pointer, or null beside the rows; `opened` says that somebody opens it. */
export type RowAim<Row> = (row: Row | null, opened?: boolean) => void

/** Sends the ordinary requests of the page behind a row to somebody who points at that row or opens it, for one row at a time and once for each. What the first answers lead to is only asked for while that row is still the one that is meant. A browser that saves data gets nothing before its page asks. */
export const rowsAhead = <Row>(
  store: AppStore,
  keyOf: (row: Row) => string,
  needs: (row: Row) => Needed,
): RowAim<Row> => {
  const read = new Set<string>()
  let under: string | null = null
  let pointed: Row | null = null
  let opened: Row | null = null
  let isReading = false
  let still: ReturnType<typeof setTimeout> | undefined

  const isMeant = (row: Row): boolean => row === pointed || row === opened
  const bring = async (row: Row, sent: Set<string>): Promise<void> => {
    const state = store.getState()
    const next = needs(row)(state).filter(
      (a) => !a.costly && !sent.has(a.id) && a.answer(state).isUninitialized,
    )
    if (next.length === 0 || !isMeant(row)) return
    for (const a of next) sent.add(a.id)
    await Promise.all(next.map((a) => a.ask(store.dispatch)))
    await bring(row, sent)
  }
  const readNext = async (): Promise<void> => {
    const row = [opened, pointed].find((r) => r !== null && !read.has(keyOf(r)))
    if (!row || isReading || savesData()) return
    isReading = true
    await bring(row, new Set())
    isReading = false
    if (isMeant(row)) read.add(keyOf(row))
    await readNext()
  }
  return (row, isOpened = false) => {
    if (isOpened) {
      opened = row
      void readNext()
      return
    }
    const key = row === null ? null : keyOf(row)
    if (key === under) return
    under = key
    pointed = null
    clearTimeout(still)
    if (row === null) return
    still = setTimeout(() => {
      pointed = row
      void readNext()
    }, ROW_AIM_MS)
  }
}

const NOWHERE: readonly string[] = []

/** Keeps what the tabs of the open page ask for ready, so that each opens with its answer; `near` are the tabs, the nearest to the open one first. Give the returned function to the strip of the tabs. */
export const useAhead = (needed: Needed, near: readonly string[] = NOWHERE): Aim => {
  const store = useAppStore()
  const kept = useRef<Aim | null>(null)
  const [from] = useState(() => new Map<string, number>())
  const order = useEffectEvent(() => near)
  useEffect(
    function keepTheTabsReady() {
      const { aim, leave } = keepAhead(store, needed, { near: () => order(), from })
      kept.current = aim
      return () => {
        kept.current = null
        leave()
      }
    },
    [store, needed, from],
  )
  return useCallback((tabs, pressed) => kept.current?.(tabs, pressed), [])
}

/** `rowsAhead` for the rows of a list on screen; `keyOf` and `needs` stay the same functions. */
export const useRowsAhead = <Row>(keyOf: (row: Row) => string, needs: (row: Row) => Needed): RowAim<Row> => {
  const store = useAppStore()
  const [aim] = useState(() => rowsAhead(store, keyOf, needs))
  useEffect(
    function pointAtNoRowOnceTheListIsGone() {
      return () => aim(null)
    },
    [aim],
  )
  return aim
}
