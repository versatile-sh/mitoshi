import { addListener, isRejectedWithValue } from '@reduxjs/toolkit'
import type { AppDispatch, AppStore, RootState } from '../app/store'
import { isLate, toProblem } from '../lib/problem'
import { isRecord } from '../lib/record'
import { askAgain } from './answers'
import { api } from './api'

type Late = { key: string; requestId: string; waitMs: number }

/** The query whose answer was not ready in time; null for anything else, a change included, because a change is never repeated by itself. */
export const lateOf = (action: unknown): Late | null => {
  if (!isRejectedWithValue(action)) return null
  const { arg, requestId } = action.meta
  if (!isRecord(arg) || typeof arg['queryCacheKey'] !== 'string') return null
  const p = toProblem(action.payload)
  return isLate(p) ? { key: arg['queryCacheKey'], requestId, waitMs: p.retryAfterS * 1000 } : null
}

const onScreen = (): Promise<void> =>
  new Promise((resolve) => {
    const look = (): void => {
      if (document.hidden) return
      document.removeEventListener('visibilitychange', look)
      resolve()
    }
    document.addEventListener('visibilitychange', look)
    look()
  })

/** Asks again by itself for every answer that was not ready in time, after the wait the server names: while somebody looks at it, and unless it was asked for meanwhile. */
export const keepAsking = (store: AppStore): (() => void) =>
  store.dispatch(
    addListener.withTypes<RootState, AppDispatch>()({
      predicate: (action) => lateOf(action) !== null,
      effect: async (action, l) => {
        const late = lateOf(action)
        if (!late) return
        await l.delay(late.waitMs)
        await l.pause(onScreen())
        const seen = l.dispatch(api.util.getMiddlewareState())
        const untouched = l.getState().api.queries[late.key]?.requestId === late.requestId
        if (untouched && (seen?.getSubscriptionCount(late.key) ?? 0) > 0)
          await l.dispatch(askAgain(late.key, null))
      },
    }),
  )
