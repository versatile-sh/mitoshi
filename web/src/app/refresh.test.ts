import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { api, setTransport } from '../api/api'
import { createTransport } from '../api/transport'
import { LocalRequest } from '../testing/localRequest'
import {
  callsOf,
  defaultRefresh,
  isOnDemand,
  countedOnly,
  listsRuns,
  lookForGithub,
  refreshCalls,
  refreshScope,
  syncAndRefetch,
} from './refresh'
import type { Route } from './route'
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
  it('is every followed repository, or the ones a page is held to, without those of this machine', () => {
    const followed = ['o/a', 'o/b', 'local/here']
    expect(refreshScope([], followed)).toEqual(['o/a', 'o/b'])
    expect(refreshScope(['o/b'], followed)).toEqual(['o/b'])
    expect(refreshScope(['local/here'], followed)).toEqual([])
  })
})

describe('refreshCalls', () => {
  const fleet = Array.from({ length: 60 }, (_, i) => `o/r${i}`)

  it('looks for new repositories, then reads every followed one in groups the server accepts', () => {
    const calls = refreshCalls([], fleet)
    expect(calls.map((c) => c.length)).toEqual([0, 25, 25, 10])
    expect(calls.flat()).toEqual(fleet)
  })

  it('reads only what the page is held to, and looks for nothing new', () => {
    expect(refreshCalls(['o/r3'], fleet)).toEqual([['o/r3']])
    expect(refreshCalls(fleet.slice(0, 26), fleet).map((c) => c.length)).toEqual([25, 1])
  })
})

describe('callsOf', () => {
  const followed = ['o/a', 'o/b', 'o/c']

  it('is the one run on the page of a run, whatever else its repository does', () => {
    expect(callsOf({ name: 'run', repo: 'o/a', id: 7, attempt: 2 }, 'var-repo=o/b', followed)).toEqual([
      { repo: 'o/a', id: 7, attempt: 2 },
    ])
  })

  it('is nothing for a pull request, whose answers are asked for themselves, and for a run of this machine', () => {
    expect(callsOf({ name: 'pr', repo: 'o/a', number: 3 }, '', followed)).toEqual([])
    expect(callsOf({ name: 'run', repo: 'local/here', id: 7, attempt: 1 }, '', [])).toEqual([])
  })

  it('is every followed repository on a page about all of them', () => {
    for (const name of ['overview', 'failures', 'runs', 'repos', 'prs', 'trends', 'cost'] as const)
      expect(callsOf({ name }, '', followed), name).toEqual([[], followed])
  })

  it('is what the filter of the page holds, and the repository of the page inside one', () => {
    expect(callsOf({ name: 'prs' }, 'range=7d&var-repo=o/a&var-repo=o/b', followed)).toEqual([['o/a', 'o/b']])
    expect(callsOf({ name: 'repo', repo: 'o/c', tab: 'runs' }, 'var-repo=o/a', followed)).toEqual([['o/c']])
  })

  it('is every followed repository while a page that shows one or all has several in its filter', () => {
    expect(callsOf({ name: 'cost' }, 'var-repo=o/a&var-repo=o/b', followed)).toEqual([[], followed])
    expect(callsOf({ name: 'cost' }, 'var-repo=o/a', followed)).toEqual([['o/a']])
  })
})

describe('listsRuns', () => {
  it.each<[Route, boolean]>([
    [{ name: 'overview' }, true],
    [{ name: 'repos' }, true],
    [{ name: 'runs' }, true],
    [{ name: 'repo', repo: 'o/a', tab: 'overview' }, true],
    [{ name: 'repo', repo: 'o/a', tab: 'runs' }, true],
    [{ name: 'repo', repo: 'o/a', tab: 'insights' }, false],
    [{ name: 'prs' }, false],
    [{ name: 'run', repo: 'o/a', id: 7, attempt: 1 }, false],
    [{ name: 'pr', repo: 'o/a', number: 3 }, false],
  ])('says whether the page shows the newest runs: %o', (route, shown) => {
    expect(listsRuns(route)).toBe(shown)
  })
})

describe('countedOnly', () => {
  it.each<[Route, string[]]>([
    [{ name: 'failures' }, ['o/a', 'o/b']],
    [{ name: 'run', repo: 'o/a', id: 7, attempt: 1 }, ['o/a', 'o/b']],
    [{ name: 'repo', repo: 'o/a', tab: 'insights' }, ['o/a', 'o/b']],
    [{ name: 'repo', repo: 'o/a', tab: 'runs' }, ['o/b']],
    [{ name: 'overview' }, []],
    [{ name: 'runs' }, []],
  ])('names the repositories that only the menu counts: %o', (route, counted) => {
    expect(countedOnly(route, '', ['o/a', 'o/b'])).toEqual(counted)
  })

  it('names those the filter of the page leaves out', () => {
    expect(countedOnly({ name: 'runs' }, 'var-repo=o/a', ['o/a', 'o/b'])).toEqual(['o/b'])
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

  it('says for the lists too whether a person asked, so that new repositories are found at once', async () => {
    const initiate = vi.spyOn(api.endpoints.refresh, 'initiate')
    await syncAndRefetch(createStore().dispatch, { sync: 'on-demand' }, [[], ['o/a']], true)
    await syncAndRefetch(createStore().dispatch, { sync: 'on-demand' }, [[]])
    expect(initiate.mock.calls.map(([arg]) => arg.asked)).toEqual([true, true, false])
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

const githubIs = (connected?: boolean): void => {
  const setup = connected === undefined ? {} : { github: { connected } }
  vi.stubGlobal('fetch', async () => Response.json(setup))
}

describe('lookForGithub', () => {
  beforeEach(() => {
    setTransport(createTransport('local'))
    vi.stubGlobal('Request', LocalRequest)
  })
  afterEach(() => {
    setTransport(createTransport('demo'))
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('reads what is on screen only once GitHub answers again, and looks less often after that', async () => {
    const calls = asked()
    const look = lookForGithub({ sync: 'on-demand' }, () => [['o/a']])
    const { dispatch } = createStore()
    githubIs()
    expect(await dispatch(look)).toBe(3000)
    githubIs(false)
    expect(await dispatch(look)).toBe(3000)
    expect(calls()).toEqual([])
    githubIs(true)
    expect(await dispatch(look)).toBe(30_000)
    expect(calls()).toEqual([['o/a']])
  })
})
