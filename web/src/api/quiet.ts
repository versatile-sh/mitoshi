import { useCallback, useContext, useEffect, useSyncExternalStore } from 'react'
import { ReactReduxContext, useDispatch, useSelector, useStore } from 'react-redux'
import { createExternalStore } from '../lib/externalStore'
import { isLate, toProblem } from '../lib/problem'
import { isRecord } from '../lib/record'

/** What a request says of itself: it changes at every reading, also when the answer stays the same. */
const OF_THE_REQUEST: ReadonlySet<string> = new Set([
  'requestId',
  'startedSeq',
  'startedTimeStamp',
  'fulfilledTimeStamp',
  'originalArgs',
  'endpointName',
  'isFetching',
  'status',
])

/** What changes besides when a failed request is made again. */
const OF_A_NEW_TRY: ReadonlySet<string> = new Set(['isError', 'isLoading'])

/** Whether two states of a request show the same thing: the same answer, the same error, or that there is none yet.
 * A failure stays what it is while it is asked again, so that no page takes "not here yet" for "there is nothing". */
export const sameAnswer = (a: unknown, b: unknown): boolean => {
  if (Object.is(a, b)) return true
  if (!isRecord(a) || !isRecord(b)) return false
  const requests = 'isUninitialized' in a && 'isUninitialized' in b
  const triedAgain = requests && a['isError'] === true && b['status'] === 'pending' && b['data'] === undefined
  const differs = (k: string): boolean =>
    !(requests && OF_THE_REQUEST.has(k)) && !(triedAgain && OF_A_NEW_TRY.has(k)) && !Object.is(a[k], b[k])
  return !Object.keys(a).some(differs) && !Object.keys(b).some(differs)
}

type Select<State, Selected> = (state: State) => Selected

const isUnanswered = <R>(r: R): r is R & Record<string, unknown> =>
  isRecord(r) && 'currentData' in r && r['currentData'] === undefined

/** What a page shows of a request that failed: its failure, never the answer to the question before it. One that was late is late until the next answer is here, also for a page that is drawn only after it was made again. */
export const asShown = <R>(r: R): R => {
  if (!isUnanswered(r) || r['error'] === undefined) return r
  const isError = r['status'] !== 'pending' || isLate(toProblem(r['error']))
  return { ...r, data: undefined, isError, isLoading: !isError }
}

/** Whether what is shown answers the question before, while the answer to this one is on its way. */
export const isOfBefore = (r: unknown): boolean =>
  isUnanswered(r) && r['status'] === 'pending' && r['data'] !== undefined

const partsOfBefore = createExternalStore(0)

const areAnyOfBefore = (): boolean => partsOfBefore.get() > 0

/** Whether some part of the page still shows the answer to the choice before. */
export const useShowsBefore = (): boolean =>
  useSyncExternalStore(partsOfBefore.subscribe, areAnyOfBefore, areAnyOfBefore)

const useAnswer = <State, Selected>(select: Select<State, Selected>): Selected => {
  const shown = useSelector((state: State) => asShown(select(state)), sameAnswer)
  const waits = isOfBefore(shown)
  useEffect(
    function tellTheFrame() {
      if (!waits) return undefined
      partsOfBefore.update((n) => n + 1)
      return () => partsOfBefore.update((n) => n - 1)
    },
    [waits],
  )
  return shown
}

/** The hooks the API is built with: a page is drawn again when its answer changes, not each time it is asked for. */
export const quietHooks = {
  useDispatch,
  useStore,
  useSelector: Object.assign(useAnswer, { withTypes: useSelector.withTypes }),
}

/** Selects an answer together with `asking`, true while it is read again, for the few parts that show that. */
export const withAsking = <R extends { isFetching: boolean }>(r: R) => ({ ...r, asking: r.isFetching })

const isAskedAgain = (state: unknown, error: unknown): boolean => {
  const own = isRecord(state) ? state['api'] : null
  const queries = isRecord(own) ? own['queries'] : null
  const answer = isRecord(error) ? error['from'] : undefined
  const ended = (q: Record<string, unknown>): boolean =>
    q['error'] === error || (answer !== undefined && q['data'] === answer)
  return (
    isRecord(queries) &&
    Object.values(queries).some((q) => isRecord(q) && q['status'] === 'pending' && ended(q))
  )
}

/** Whether the request that ended in `error`, or in the answer that `error` was read `from`, is on its way again. */
export const useAskedAgain = (error: unknown): boolean => {
  const store = useContext(ReactReduxContext)?.store
  const hear = useCallback((told: () => void) => store?.subscribe(told) ?? (() => {}), [store])
  const asked = (): boolean =>
    store !== undefined && error !== undefined && isAskedAgain(store.getState(), error)
  return useSyncExternalStore(hear, asked, asked)
}
