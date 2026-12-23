import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { api, setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { createStore } from '../../app/store'
import { LocalRequest } from '../../testing/localRequest'
import { forgetAnswers, keptAnswers } from './browserCache'

const probe = api.injectEndpoints({
  endpoints: (b) => ({ probeOfKept: b.query<{ n: number }, string>({ query: (path) => ({ path }) }) }),
})

const asked: string[] = []
let store = createStore()

beforeEach(() => {
  asked.length = 0
  setTransport(createTransport('local'))
  vi.stubGlobal('Request', LocalRequest)
  vi.stubGlobal('fetch', (r: Request) => {
    asked.push(new URL(r.url).pathname)
    return Promise.resolve(Response.json({ n: asked.length }))
  })
  store = createStore()
})

afterEach(() => {
  store.dispatch(api.util.resetApiState())
  setTransport(createTransport('demo'))
  vi.unstubAllGlobals()
})

const answerOf = (path: string) => probe.endpoints.probeOfKept.select(path)(store.getState()).data

describe('forgetAnswers', () => {
  it('forgets the page before and reads the one on screen again, which keeps its answer meanwhile', async () => {
    const before = store.dispatch(probe.endpoints.probeOfKept.initiate('before'))
    await before
    before.unsubscribe()
    await store.dispatch(probe.endpoints.probeOfKept.initiate('now'))
    expect(keptAnswers(store.getState())).toBe(2)

    store.dispatch(forgetAnswers())
    expect(answerOf('before')).toBeUndefined()
    expect(answerOf('now')).toEqual({ n: 2 })
    await vi.waitFor(() => expect(answerOf('now')).toEqual({ n: 3 }))
    expect(asked).toEqual(['/api/before', '/api/now', '/api/now'])
    expect(keptAnswers(store.getState())).toBe(1)
  })
})
