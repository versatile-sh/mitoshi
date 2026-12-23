import { isRejected, type Middleware } from '@reduxjs/toolkit'
import type { AppDispatch } from '../app/store'
import { isEarly, noteEarly } from '../lib/reads'
import { isRecord } from '../lib/record'
import { askAgain, forget } from './answers'
import { NOT_HELD } from './api'

type Ended = { payload?: unknown; meta: { arg: unknown; condition: boolean } }

const settle =
  ({ payload, meta }: Ended) =>
  (dispatch: AppDispatch): void => {
    if (!isRecord(meta.arg)) return
    const { endpointName: name, originalArgs, queryCacheKey: key, subscribe } = meta.arg
    if (typeof name !== 'string' || typeof key !== 'string') return
    if (isRecord(payload) && payload['status'] === NOT_HELD) {
      dispatch(forget(name, originalArgs))
      return
    }
    if (!meta.condition || subscribe !== true || !isEarly(key)) return
    noteEarly(key, false)
    void dispatch(askAgain(key, null))
  }

/** Keeps what was read ahead honest: a refused read leaves nothing behind, and the first part of a page that shows such an answer sends the ordinary request it would have sent without it, since nobody asked yet whether the answer is still right. */
export const settleEarly: Middleware = ({ dispatch }) => {
  const ask: AppDispatch = dispatch
  return (next) => (action) => {
    const done = next(action)
    if (isRejected(action)) ask(settle(action))
    return done
  }
}
