import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { api } from '../api/api'
import { defaultRefresh, isOnDemand, viewedRepos } from './refresh'
import { createStore } from './store'

describe('defaultRefresh', () => {
  it('is off in demo and on a local server that reads GitHub on demand', () => {
    expect(defaultRefresh({ mode: 'demo' })).toBe('off')
    expect(defaultRefresh({ mode: 'local', sync: 'on-demand' })).toBe('off')
  })

  it('stays every minute for a background local server and a team server', () => {
    expect(defaultRefresh({ mode: 'local', sync: 'background' })).toBe('1m')
    expect(defaultRefresh({ mode: 'server' })).toBe('1m')
  })
})

describe('isOnDemand', () => {
  it('is true only for the on-demand sync mode', () => {
    expect(isOnDemand({ sync: 'on-demand' })).toBe(true)
    expect(isOnDemand({ sync: 'background' })).toBe(false)
    expect(isOnDemand({})).toBe(false)
  })
})

const settled = () => new Promise((resolve) => setTimeout(resolve, 650))

describe('viewedRepos', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('lists the repositories of the mounted queries and drops one when it unmounts', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => Promise.resolve(new Response('[]', { headers: { 'content-type': 'application/json' } }))),
    )
    const store = createStore()
    expect(viewedRepos(store.getState())).toEqual([])
    const a = store.dispatch(api.endpoints.runs.initiate({ repo: 'o/a' }))
    const b = store.dispatch(api.endpoints.runs.initiate({ repo: 'o/b' }))
    await Promise.all([a, b])
    await settled()
    expect(viewedRepos(store.getState())).toEqual(['o/a', 'o/b'])
    a.unsubscribe()
    await settled()
    expect(viewedRepos(store.getState())).toEqual(['o/b'])
    b.unsubscribe()
  })
})
