import { useCallback, useEffect, useRef } from 'react'
import { useAppStore } from '../app/hooks'
import type { AppDispatch, AppStore, RootState } from '../app/store'
import { whenIdle } from '../lib/idle'
import { readAs } from '../lib/reads'

type Answer<T> = { isUninitialized: boolean; data?: T | undefined }

/** A query that a tab asks when it opens, to be asked before that. With a `tab` the server may have to ask GitHub, so the query waits until somebody is about to open that tab. */
export type Ahead<T = unknown> = {
  answer: (state: RootState) => Answer<T>
  ask: (dispatch: AppDispatch) => void
  tab: string | null
}

type Endpoint<Arg, T> = {
  select: (arg: Arg) => (state: RootState) => Answer<T>
  initiate: (
    arg: Arg,
    how: { subscribe: false },
  ) => (dispatch: AppDispatch, getState: () => RootState, extra: undefined) => unknown
}

/** The query of `endpoint` with the argument that the tab asks it with; without a `tab`, the server answers it without a request to GitHub. */
export const ahead = <Arg, T>(
  endpoint: Endpoint<Arg, T>,
  arg: Arg,
  { tab = null }: { tab?: string | null } = {},
): Ahead<T> => ({
  answer: endpoint.select(arg),
  ask: (dispatch) => void dispatch(endpoint.initiate(arg, { subscribe: false })),
  tab,
})

/** What the tabs of a page ask for, as far as the answers that are here tell. */
export type Needed = (state: RootState) => readonly Ahead[]

/** Names the tabs that somebody is about to open: under the pointer, beside the one with the focus, or `pressed`. */
export type Aim = (tabs: readonly string[], pressed?: boolean) => void

/** A pointer that only crosses the tabs is on none of them for this long. */
export const AIM_MS = 65

/** Asks for what is `needed` and not here while the window is on screen: the pieces the server has by itself whenever the browser is idle, the others once each time somebody aims at their tab. */
export const keepAhead = (store: AppStore, needed: Needed): { aim: Aim; leave: () => void } => {
  const taken = new Set<Ahead>()
  let aimed: readonly string[] = []
  let stop: (() => void) | null = null
  let still: ReturnType<typeof setTimeout> | undefined

  const missing = (of: (tab: string | null) => boolean): Ahead[] => {
    const state = store.getState()
    return needed(state).filter((a) => of(a.tab) && a.answer(state).isUninitialized)
  }
  const free = (): Ahead[] => missing((tab) => tab === null)
  const askFree = (): void => {
    for (const a of free()) readAs('held', () => a.ask(store.dispatch))
    stop = null
  }
  const look = (): void => {
    if (document.hidden) return
    for (const a of missing((tab) => tab !== null && aimed.includes(tab))) {
      if (taken.has(a)) continue
      taken.add(a)
      a.ask(store.dispatch)
    }
    if (!stop && free().length > 0) stop = whenIdle(askFree)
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

  const forget = store.subscribe(look)
  document.addEventListener('visibilitychange', look)
  look()
  return {
    aim,
    leave: () => {
      forget()
      document.removeEventListener('visibilitychange', look)
      clearTimeout(still)
      stop?.()
    },
  }
}

/** Keeps what the tabs of the open page ask for ready, so that each opens with its answer; give the returned function to the strip of the tabs. */
export const useAhead = (needed: Needed): Aim => {
  const store = useAppStore()
  const kept = useRef<Aim | null>(null)
  useEffect(
    function keepTheTabsReady() {
      const { aim, leave } = keepAhead(store, needed)
      kept.current = aim
      return () => {
        kept.current = null
        leave()
      }
    },
    [store, needed],
  )
  return useCallback((tabs, pressed) => kept.current?.(tabs, pressed), [])
}
