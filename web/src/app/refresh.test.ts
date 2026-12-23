import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { api } from '../api/api'
import { callsOf, defaultRefresh, isOnDemand, refreshCalls, refreshScope, syncAndRefetch } from './refresh'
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

describe('refreshScope', () => {
  const followed = ['o/a', 'o/b', 'local/here']

  it('is every followed repository on a page about all of them, without the ones of this machine', () => {
    for (const name of [
      'overview',
      'failures',
      'runs',
      'repos',
      'prs',
      'trends',
      'queue',
      'e2e',
      'cost',
      'delivery',
      'tuning',
    ] as const)
      expect(refreshScope({ name }, followed)).toEqual(['o/a', 'o/b'])
  })

  it('is one repository on a page about it', () => {
    expect(refreshScope({ name: 'repo', repo: 'o/b', tab: 'runs' }, followed)).toEqual(['o/b'])
    expect(refreshScope({ name: 'run', repo: 'o/c', id: 1, attempt: 1 }, followed)).toEqual(['o/c'])
    expect(refreshScope({ name: 'pr', repo: 'o/a', number: 7 }, followed)).toEqual(['o/a'])
  })
})

describe('refreshCalls', () => {
  const fleet = Array.from({ length: 60 }, (_, i) => `o/r${i}`)

  it('looks for new repositories, then reads every followed one in groups the server accepts', () => {
    const calls = refreshCalls({ name: 'overview' }, fleet)
    expect(calls.map((c) => c.length)).toEqual([0, 25, 25, 10])
    expect(calls.flat()).toEqual(fleet)
  })

  it('reads only the repository of the page inside one', () => {
    expect(refreshCalls({ name: 'repo', repo: 'o/r3', tab: 'overview' }, fleet)).toEqual([['o/r3']])
  })
})

describe('callsOf', () => {
  it('is the one run on the page of a run, whatever else its repository does', () => {
    expect(callsOf({ name: 'run', repo: 'o/a', id: 7, attempt: 2 }, ['o/a', 'o/b'])).toEqual([
      { repo: 'o/a', id: 7, attempt: 2 },
    ])
  })

  it('is nothing for a pull request, whose answers are asked for themselves, and for a run of this machine', () => {
    expect(callsOf({ name: 'pr', repo: 'o/a', number: 3 }, ['o/a'])).toEqual([])
    expect(callsOf({ name: 'run', repo: 'local/here', id: 7, attempt: 1 }, [])).toEqual([])
  })

  it('is every followed repository on a page about all of them', () => {
    expect(callsOf({ name: 'prs' }, ['o/a', 'o/b'])).toEqual([[], ['o/a', 'o/b']])
  })
})

const asked = () => {
  const initiate = vi.spyOn(api.endpoints.refresh, 'initiate')
  return () => initiate.mock.calls.map(([arg]) => (arg.run ? arg : arg.repos))
}

describe('syncAndRefetch', () => {
  afterEach(() => vi.restoreAllMocks())

  it('makes every call of an on-demand server, also after one that failed', async () => {
    const calls = asked()
    await syncAndRefetch(createStore().dispatch, { sync: 'on-demand' }, [[], ['o/a', 'o/b'], ['o/c']])
    expect(calls()).toEqual([[], ['o/a', 'o/b'], ['o/c']])
  })

  it('names the run whose page is refreshed, and says whether a person asked', async () => {
    const calls = asked()
    const run = { repo: 'o/a', id: 7, attempt: 0 }
    await syncAndRefetch(createStore().dispatch, { sync: 'on-demand' }, [run], true)
    await syncAndRefetch(createStore().dispatch, { sync: 'on-demand' }, [run])
    const sent = { repos: ['o/a'], run: { id: 7, attempt: 0 } }
    expect(calls()).toEqual([
      { ...sent, asked: true },
      { ...sent, asked: false },
    ])
  })

  it('lets a person who refreshes wait for the timer, and the timer join whatever goes on', async () => {
    const calls = asked()
    const { dispatch } = createStore()
    const timer = syncAndRefetch(dispatch, { sync: 'on-demand' }, [['o/a']])
    const click = syncAndRefetch(dispatch, { sync: 'on-demand' }, [['o/b']], true)
    const next = syncAndRefetch(dispatch, { sync: 'on-demand' }, [['o/c']])
    await Promise.all([timer, click, next])
    expect(calls()).toEqual([['o/a'], ['o/b']])
  })

  it('asks a team server for nothing, since it polls GitHub by itself', async () => {
    const calls = asked()
    await syncAndRefetch(createStore().dispatch, {}, [['o/a']])
    expect(calls()).toEqual([])
  })
})
