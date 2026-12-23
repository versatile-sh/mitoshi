import { QueryStatus } from '@reduxjs/toolkit/query'
import { useEffect } from 'react'
import { useAppStore } from '../app/hooks'
import type { AppDispatch, AppStore, RootState } from '../app/store'
import { whenIdle } from '../lib/idle'
import { readAs } from '../lib/reads'
import { askAgain } from './answers'
import { api } from './api'

type Answer<T> = { isUninitialized: boolean; data?: T | undefined }
type Sent = PromiseLike<unknown> & { queryCacheKey: string }

/** A query that a tab asks when it opens, to be asked before that; `ofGitHub` says that the server may have held its answer for long. */
export type Ahead<T = unknown> = {
  answer: (state: RootState) => Answer<T>
  ask: (dispatch: AppDispatch) => Sent
  ofGitHub: boolean
}

type Endpoint<Arg, T> = {
  select: (arg: Arg) => (state: RootState) => Answer<T>
  initiate: (
    arg: Arg,
    how: { subscribe: false },
  ) => (dispatch: AppDispatch, getState: () => RootState, extra: undefined) => Sent
}

/** The query of `endpoint` with the argument that the tab asks it with. */
export const ahead = <Arg, T>(
  endpoint: Endpoint<Arg, T>,
  arg: Arg,
  { ofGitHub = false }: { ofGitHub?: boolean } = {},
): Ahead<T> => ({
  answer: endpoint.select(arg),
  ask: (dispatch) => dispatch(endpoint.initiate(arg, { subscribe: false })),
  ofGitHub,
})

/** What the tabs of a page ask for, as far as the answers that are here tell. */
export type Needed = (state: RootState) => readonly Ahead[]

const unseen = new WeakMap<AppStore, Set<string>>()

const unseenOf = (store: AppStore): Set<string> => {
  const known = unseen.get(store) ?? new Set<string>()
  unseen.set(store, known)
  return known
}

/** Asks for what is `needed` and not here each time the browser is idle and the window on screen. The server answers with what it holds; an answer of GitHub is checked once a tab shows it. Returns how to stop. */
export const keepAhead = (store: AppStore, needed: Needed): (() => void) => {
  const early = unseenOf(store)
  const shown = store.dispatch(api.util.getMiddlewareState())
  let stop: (() => void) | null = null
  let over = false

  const missing = (): Ahead[] => {
    const state = store.getState()
    return needed(state).filter((a) => a.answer(state).isUninitialized)
  }
  const checkShown = (): void => {
    for (const key of early) {
      if ((shown?.getSubscriptionCount(key) ?? 0) === 0) continue
      early.delete(key)
      if (store.getState().api.queries[key]?.status !== QueryStatus.pending)
        void store.dispatch(askAgain(key, null))
    }
  }
  const look = (): void => {
    checkShown()
    if (!stop && !document.hidden && missing().length > 0) stop = whenIdle(ask)
  }
  const ask = (): void => {
    for (const a of missing()) {
      const sent = readAs('held', () => a.ask(store.dispatch))
      if (!a.ofGitHub) continue
      void sent.then(() => {
        early.add(sent.queryCacheKey)
        if (!over) checkShown()
      })
    }
    stop = null
  }

  const forget = store.subscribe(look)
  document.addEventListener('visibilitychange', look)
  look()
  return () => {
    over = true
    forget()
    document.removeEventListener('visibilitychange', look)
    stop?.()
  }
}

/** Keeps what the tabs of the open page ask for ready, so that each opens with its answer. */
export const useAhead = (needed: Needed): void => {
  const store = useAppStore()
  useEffect(
    function keepTheTabsReady() {
      return keepAhead(store, needed)
    },
    [store, needed],
  )
}
