import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { api, setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { createStore } from '../../app/store'
import { LocalRequest } from '../../testing/localRequest'
import { forgetAnswers, keptAnswers } from './browserCache'

const probe = api.injectEndpoints({
  endpoints: (b) => ({ kept: b.query<{ n: number }, string>({ query: (path) => ({ path }) }) }),
})

const asked: string[] = []

beforeEach(() => {
  asked.length = 0
  setTransport(createTransport('local'))
  vi.stubGlobal('Request', LocalRequest)
  vi.stubGlobal('fetch', (r: Request) => {
    asked.push(new URL(r.url).pathname)
    return Promise.resolve(Response.json({ n: asked.length }))
  })
})

afterEach(() => {
  setTransport(createTransport('demo'))
  vi.unstubAllGlobals()
})

const answerOf = (store: ReturnType<typeof createStore>, path: string) =>
  probe.endpoints.kept.select(path)(store.getState()).data

describe('forgetAnswers', () => {
  it('forgets the page before and reads the one on screen again, which keeps its answer meanwhile', async () => {
    const store = createStore()
    const before = store.dispatch(probe.endpoints.kept.initiate('before'))
    await before
    before.unsubscribe()
    await store.dispatch(probe.endpoints.kept.initiate('now'))
    expect(keptAnswers(store.getState())).toBe(2)

    store.dispatch(forgetAnswers())
    expect(answerOf(store, 'before')).toBeUndefined()
    expect(answerOf(store, 'now')).toEqual({ n: 2 })
    await vi.waitFor(() => expect(answerOf(store, 'now')).toEqual({ n: 3 }))
    expect(asked).toEqual(['/api/before', '/api/now', '/api/now'])
    expect(keptAnswers(store.getState())).toBe(1)
  })
})
