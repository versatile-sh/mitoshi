import { configureStore } from '@reduxjs/toolkit'
import { createApi } from '@reduxjs/toolkit/query'
import { describe, expect, it } from 'vite-plus/test'
import { asShown, isOfBefore, sameAnswer, withAsking } from './quiet'

const runs = [{ id: 1 }]
const read = {
  isUninitialized: false,
  isLoading: false,
  isSuccess: true,
  isError: false,
  isFetching: false,
  status: 'fulfilled',
  requestId: 'a',
  startedTimeStamp: 1,
  fulfilledTimeStamp: 2,
  data: runs,
  currentData: runs,
}

describe('when a page is drawn again', () => {
  it('stays as it is while the same answer is asked for again and arrives', () => {
    const asked = { ...read, isFetching: true, status: 'pending', requestId: 'b', startedTimeStamp: 3 }
    const answered = { ...asked, isFetching: false, status: 'fulfilled', fulfilledTimeStamp: 4 }
    expect(sameAnswer(read, asked)).toBe(true)
    expect(sameAnswer(asked, answered)).toBe(true)
  })

  it('changes with the answer, with an error and with the first answer', () => {
    expect(sameAnswer(read, { ...read, data: [], currentData: [] })).toBe(false)
    expect(sameAnswer(read, { ...read, isError: true, error: { status: 500 } })).toBe(false)
    expect(sameAnswer({ ...read, isError: true, error: { status: 500 } }, read)).toBe(false)
    expect(sameAnswer({ isUninitialized: false, isLoading: true }, read)).toBe(false)
  })

  it('changes with everything a part picked for itself, whatever its name', () => {
    expect(sameAnswer({ status: 'queued' }, { status: 'completed' })).toBe(false)
    expect(sameAnswer({ isFetching: false }, { isFetching: true })).toBe(false)
  })

  it('changes with the reading itself for a part that shows it', () => {
    expect(sameAnswer(withAsking(read), withAsking({ ...read, isFetching: true }))).toBe(false)
  })
})

describe('the state the library really keeps of a request', () => {
  const real = createApi({
    baseQuery: () => ({ data: [1] }),
    endpoints: (b) => ({ runs: b.query<number[], string>({ query: (repo) => repo }) }),
  })
  const store = configureStore({
    reducer: { [real.reducerPath]: real.reducer },
    middleware: (rest) => rest().concat(real.middleware),
  })
  const seen = () => real.endpoints.runs.select('a')(store.getState())

  it('has no field that differs between two readings of one answer', async () => {
    const waiting = { ...seen(), isUninitialized: false, isLoading: true, status: 'pending' }
    const first = store.dispatch(real.endpoints.runs.initiate('a'))
    expect(sameAnswer(waiting, seen())).toBe(true)
    await first
    const answered = seen()
    expect(sameAnswer(waiting, answered)).toBe(false)
    const again = first.refetch()
    const asked = { ...seen(), isLoading: false, isSuccess: true }
    expect(sameAnswer(answered, asked)).toBe(true)
    await again
    expect(sameAnswer(answered, seen())).toBe(true)
    first.unsubscribe()
  })
})

describe('a failure that is asked again', () => {
  const answers: ({ data: number[] } | { error: { status: number } })[] = []
  const real = createApi({
    baseQuery: () => answers.shift() ?? { data: [] },
    endpoints: (b) => ({ runs: b.query<number[], string>({ query: (repo) => repo }) }),
  })
  const store = configureStore({
    reducer: { [real.reducerPath]: real.reducer },
    middleware: (rest) => rest().concat(real.middleware),
  })
  const seen = () => real.endpoints.runs.select('a')(store.getState())

  it('stays on the page until another answer is here, because nothing here yet is not nothing', async () => {
    answers.push({ error: { status: 504 } }, { error: { status: 504 } }, { data: [1] })
    const first = store.dispatch(real.endpoints.runs.initiate('a'))
    await first
    const failed = seen()
    const second = first.refetch()
    expect(seen().isError).toBe(false)
    expect(sameAnswer(failed, seen())).toBe(true)
    await second
    const failedAgain = seen()
    expect(sameAnswer(failed, failedAgain)).toBe(false)
    const third = first.refetch()
    expect(sameAnswer(failedAgain, seen())).toBe(true)
    await third
    expect(sameAnswer(failedAgain, seen())).toBe(false)
    first.unsubscribe()
  })

  it('still shows a part that wants to know that it is asked again', () => {
    const failed = { ...read, data: undefined, isError: true, status: 'rejected' }
    const again = { ...failed, isError: false, isLoading: true, isFetching: true, status: 'pending' }
    expect(sameAnswer(failed, again)).toBe(true)
    expect(sameAnswer(withAsking(failed), withAsking(again))).toBe(false)
  })

  it('is a skeleton where the page opens only now', () => {
    const opening = { ...read, data: undefined, isLoading: true, isFetching: true, status: 'pending' }
    expect(sameAnswer(opening, { ...opening, isError: true, isLoading: false, status: 'rejected' })).toBe(
      false,
    )
  })
})

describe('the answer to the question before', () => {
  const waiting = { ...read, currentData: undefined, isFetching: true, status: 'pending' }
  const error = { status: 502, data: { code: 'upstream', status: 502, title: 'Bad Gateway' } }
  const failed = { ...waiting, isSuccess: false, isError: true, isFetching: false, status: 'rejected', error }

  it('stays while the one to this question is on its way, and the frame can tell', () => {
    expect(asShown(waiting)).toBe(waiting)
    expect(isOfBefore(waiting)).toBe(true)
  })

  it('is not what a page shows that opens, or whose own answer is read again', () => {
    expect(isOfBefore({ ...waiting, data: undefined })).toBe(false)
    expect(isOfBefore({ ...read, isFetching: true, status: 'pending' })).toBe(false)
    expect(isOfBefore(read)).toBe(false)
  })

  it('goes when this question fails, and stays away while it is asked again', () => {
    const shown = asShown(failed)
    expect(shown).toMatchObject({ data: undefined, isError: true, isLoading: false })
    const again = asShown({ ...failed, isError: false, isFetching: true, status: 'pending' })
    expect(again).toMatchObject({ data: undefined, isError: false, isLoading: true })
    expect(sameAnswer(shown, again)).toBe(true)
    expect(isOfBefore(again)).toBe(false)
  })

  it('is not lost with a refresh that fails, which leaves the answer to the same question', () => {
    const old = { ...read, isError: true, status: 'rejected', error }
    expect(asShown(old)).toBe(old)
  })
})

const sources = import.meta.glob<string>('../**/*.tsx', { query: '?raw', import: 'default', eager: true })

describe('what a component reads of a request', () => {
  it('is its answer: whether it is read again comes from `withAsking`, because the plain field does not wake a component', () => {
    const readers = Object.entries(sources)
      .filter(([file]) => !file.includes('.test.'))
      .filter(([, text]) => /\b(?:isFetching|fulfilledTimeStamp|startedTimeStamp)\b/.test(text))
      .map(([file]) => file)
    expect(readers).toEqual([])
  })
})
