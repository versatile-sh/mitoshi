import { useDispatch, useSelector, useStore } from 'react-redux'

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

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null

/** Whether two states of a request show the same thing: the same answer, the same error, or that there is none yet. */
export const sameAnswer = (a: unknown, b: unknown): boolean => {
  if (Object.is(a, b)) return true
  if (!isRecord(a) || !isRecord(b)) return false
  const requests = 'isUninitialized' in a && 'isUninitialized' in b
  const differs = (k: string): boolean => !(requests && OF_THE_REQUEST.has(k)) && !Object.is(a[k], b[k])
  return !Object.keys(a).some(differs) && !Object.keys(b).some(differs)
}

type Select<State, Selected> = (state: State) => Selected

const useAnswer = <State, Selected>(select: Select<State, Selected>): Selected =>
  useSelector(select, sameAnswer)

/** The hooks the API is built with: a page is drawn again when its answer changes, not each time it is asked for. */
export const quietHooks = {
  useDispatch,
  useStore,
  useSelector: Object.assign(useAnswer, { withTypes: useSelector.withTypes }),
}

/** Selects an answer together with `asking`, true while it is read again, for the few parts that show that. */
export const withAsking = <R extends { isFetching: boolean }>(r: R) => ({ ...r, asking: r.isFetching })
