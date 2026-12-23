import { configureStore } from '@reduxjs/toolkit'
import { createApi } from '@reduxjs/toolkit/query'
import { describe, expect, it } from 'vite-plus/test'
import { sameAnswer, withAsking } from './quiet'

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
