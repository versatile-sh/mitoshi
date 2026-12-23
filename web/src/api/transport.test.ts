import { existsSync } from 'node:fs'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import demoProfile from '../../public/demo/tests/profile.json'
import { readProfile } from '../features/livetests/types'
import { ConfigUnavailableError, createTransport, detectMode } from './transport'

const stubLocation = (search: string): void => {
  vi.stubGlobal('location', { search })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('the demo transport', () => {
  it('serves the files, context and workflow of the demo pull requests and run', () => {
    stubLocation('?demo')
    const t = createTransport('demo')
    expect(t.url({ path: 'pr/files', params: { repo: 'o/r', number: 709 } })).toBe('/demo/pr/files-709.json')
    expect(t.url({ path: 'pr/context', params: { repo: 'o/r', number: 709 } })).toBe(
      '/demo/pr/context-709.json',
    )
    expect(t.url({ path: 'pr/e2e', params: { repo: 'o/r', number: 709 } })).toBe('/demo/pr/e2e-709.json')
    expect(t.url({ path: 'run/workflow', params: { repo: 'o/r', id: 1 } })).toBe('/demo/run/workflow.json')
    expect(t.url({ path: 'repo/workflows', params: { repo: 'o/r' } })).toBe('/demo/repo/workflows.json')
  })

  it('serves the files of a repository of the sample, and those of the first one for any other', () => {
    stubLocation('?demo=live')
    const t = createTransport('demo')
    const shop = { repo: 'versatile-sh/web-shop' }
    expect(t.url({ path: 'runs', params: shop })).toBe('/demo/fleet/web-shop/runs.json')
    expect(t.url({ path: 'prs/page', params: { ...shop, state: 'open' } })).toBe(
      '/demo/fleet/web-shop/prs/page-open.json',
    )
    expect(t.url({ path: 'prs/page', params: { ...shop, state: 'all' } })).toBe(
      '/demo/fleet/web-shop/prs/page.json',
    )
    expect(t.url({ path: 'prs/page', params: { repo: 'versatile-sh/vtc', state: 'closed' } })).toBe(
      '/demo/prs/page-closed.json',
    )
    expect(t.url({ path: 'run/graph', params: { ...shop, id: 1 } })).toBe(
      '/demo/fleet/web-shop/run/graph.json',
    )
    expect(t.url({ path: 'overview', params: shop })).toBe('/demo/overview.json')
    expect(t.url({ path: 'runs', params: { repo: 'versatile-sh/vtc' } })).toBe('/demo/runs.json')
    expect(t.url({ path: 'runs', params: { repo: 'versatile-sh/../x' } })).toBe('/demo/runs.json')
  })

  it('serves the cache and every browser test of the run of the shop, which no other sample repository has', () => {
    stubLocation('?demo')
    const t = createTransport('demo')
    const shop = { repo: 'versatile-sh/web-shop', id: 1, attempt: 1 }
    expect(t.url({ path: 'run/cache', params: shop })).toBe('/demo/fleet/web-shop/run/cache.json')
    expect(t.url({ path: 'run/e2e/test', params: { ...shop, test: '../x' } })).toBe(
      '/demo/fleet/web-shop/run/e2e/test/..%2Fx.json',
    )
    expect(t.url({ path: 'run/cache', params: { ...shop, repo: 'versatile-sh/vxc' } })).toBe(
      '/demo/run/cache.json',
    )
  })

  it('serves the test results of the shop from its own folder, every test in one file for two orders', () => {
    stubLocation('?demo')
    const t = createTransport('demo')
    const own = '/demo/fleet/web-shop'
    const at = (path: string, params = {}) =>
      t.url({ path, params: { repo: 'versatile-sh/web-shop', ...params } })
    expect(at('e2e')).toBe(`${own}/e2e.json`)
    expect(at('e2e/tests', { sort: 'all' })).toBe(`${own}/e2e/tests.json`)
    expect(at('e2e/tests', { sort: 'failing' })).toBe(`${own}/e2e/tests-failing.json`)
    expect(at('e2e/tests', { sort: 'slowest' })).toBe(`${own}/e2e/tests.json`)
    expect(at('e2e/tests', { sort: 'flaky' })).toBe(`${own}/e2e/tests-flaky.json`)
    expect(at('e2e/errors/tests', { error: '../x' })).toBe(`${own}/e2e/errors/..%2Fx.json`)
    expect(at('e2e/history', { test: '../x' })).toBe(`${own}/e2e/history/..%2Fx.json`)
    expect(at('e2e', { repo: 'versatile-sh/vxc' })).toBe('/demo/e2e.json')
  })

  it('serves a CSV file of the shop where it has one', () => {
    stubLocation('?demo')
    const t = createTransport('demo')
    const csv = (path: string) =>
      t.url({ path, params: { repo: 'versatile-sh/web-shop', sort: 'flaky', format: 'csv' } })
    const own = ['run/e2e', 'e2e', 'e2e/suites', 'e2e/specs', 'e2e/tests', 'e2e/errors']
    for (const path of [...own, 'e2e/errors/tests', 'e2e/history']) {
      expect(csv(path)).toBe(`/demo/fleet/web-shop/${path}.csv`)
      expect(existsSync(new URL(`../../public${csv(path)}`, import.meta.url))).toBe(true)
    }
    expect(csv('cost')).toBe('/demo/cost.csv')
  })

  it('serves the interface of the demo run, a view by a name that every file system takes', () => {
    stubLocation('?demo')
    const t = createTransport('demo')
    const view = (name: string) =>
      t.url({ path: 'run/interface/view', params: { repo: 'o/r', id: 1, view: name } })
    expect(t.url({ path: 'pr/interface', params: { repo: 'o/r', number: 712 } })).toBe(
      '/demo/pr/interface-712.json',
    )
    expect(view('#/run/:owner/:repo?tab=tests')).toBe(
      '/demo/run/interface/view/run-owner-repo-tab-tests.json',
    )
    expect(view('#/')).toBe('/demo/run/interface/view/home.json')
    expect(view('../../../secret')).toBe('/demo/run/interface/view/secret.json')
    expect(t.url({ path: 'interface', params: { list: 'rules', format: 'csv' } })).toBe(
      '/demo/interface/rules.csv',
    )
  })

  it('serves the browser tests of the demo run, and those of another run when the address asks', () => {
    const t = createTransport('demo')
    const run = { repo: 'o/r', id: 1, attempt: 1 }
    stubLocation('?demo')
    expect(t.url({ path: 'run/e2e', params: run })).toBe('/demo/run/e2e.json')
    expect(t.url({ path: 'run/e2e/timeline', params: run })).toBe('/demo/run/e2e/timeline.json')
    expect(t.url({ path: 'run/e2e/test', params: { ...run, test: 'ab12' } })).toBe(
      '/demo/run/e2e/test/ab12.json',
    )
    stubLocation('?demo&e2e=cypress')
    expect(t.url({ path: 'run/e2e', params: run })).toBe('/demo/run/e2e-cypress.json')
    expect(t.url({ path: 'run/e2e/compare', params: run })).toBe('/demo/run/e2e/compare-cypress.json')
    stubLocation('?demo&e2e=rerun')
    expect(t.url({ path: 'run/e2e/timeline', params: run })).toBe('/demo/run/e2e/timeline-rerun.json')
    stubLocation('?demo&e2e=../../secret')
    expect(t.url({ path: 'run/e2e', params: run })).toBe('/demo/run/e2e.json')
  })

  it('serves the steps, the pages, the pictures and the source of a recorded attempt', () => {
    stubLocation('?demo')
    const t = createTransport('demo')
    const of = { repo: 'o/r', id: 1, attempt: 1, test: 'ab12', media: 'cd34' }
    const base = '/demo/run/e2e/replay/cd34'
    expect(t.url({ path: 'run/e2e/replay', params: of })).toBe(`${base}.json`)
    expect(t.url({ path: 'run/e2e/replay/page', params: { ...of, n: 3 } })).toBe(`${base}/page-3.html`)
    expect(t.url({ path: 'run/e2e/replay/frame', params: { ...of, n: 3 } })).toBe(`${base}/frame-3.jpg`)
    expect(t.url({ path: 'run/e2e/replay/source', params: { ...of, n: 3 } })).toBe(`${base}/source-3.json`)
  })

  it('serves a run whose browser suite still runs when the address asks, and nothing else of it', () => {
    stubLocation('?demo=live')
    const t = createTransport('demo')
    const run = { repo: 'o/r', id: 1, attempt: 1 }
    expect(
      (
        ['run', 'run/graph', 'run/diagnosis', 'run/tests', 'run/e2e', 'run/e2e/timeline', 'trends'] as const
      ).map((path) => t.url({ path, params: run })),
    ).toEqual([
      '/demo/run-live.json',
      '/demo/graph-live.json',
      '/demo/diagnosis-live.json',
      '/demo/run/tests-live.json',
      '/demo/run/e2e-live.json',
      '/demo/run/e2e/timeline-live.json',
      '/demo/trends.json',
    ])
    stubLocation('?demo=small')
    expect(t.url({ path: 'run/tests', params: run })).toBe('/demo/run/tests.json')
    expect(t.url({ path: 'run/e2e', params: run })).toBe('/demo/run/e2e.json')
  })

  it('serves a fixture per ranking and per test history, and never leaves the sample folder', () => {
    stubLocation('?demo')
    const t = createTransport('demo')
    expect(t.url({ path: 'e2e', params: { repo: '' } })).toBe('/demo/e2e.json')
    expect(t.url({ path: 'e2e/specs', params: { repo: '' } })).toBe('/demo/e2e/specs.json')
    expect(t.url({ path: 'e2e/tests', params: { sort: 'all' } })).toBe('/demo/e2e/tests.json')
    expect(t.url({ path: 'e2e/tests', params: {} })).toBe('/demo/e2e/tests.json')
    expect(t.url({ path: 'e2e/tests', params: { sort: 'failing' } })).toBe('/demo/e2e/tests-failing.json')
    expect(t.url({ path: 'e2e/tests', params: { sort: 'flaky' } })).toBe('/demo/e2e/tests-flaky.json')
    expect(t.url({ path: 'e2e/history', params: { test: 'ab12' } })).toBe('/demo/e2e/history/ab12.json')
    expect(t.url({ path: 'e2e/history', params: { test: '../../x' } })).toBe(
      '/demo/e2e/history/..%2F..%2Fx.json',
    )
    expect(t.url({ path: 'e2e/errors', params: { repo: '' } })).toBe('/demo/e2e/errors.json')
    expect(t.url({ path: 'e2e/errors/tests', params: { error: '../../x' } })).toBe(
      '/demo/e2e/errors/..%2F..%2Fx.json',
    )
  })

  it('serves one CSV file for each kind of list, whatever the list is filtered by', () => {
    stubLocation('?demo&e2e=cypress')
    const t = createTransport('demo')
    const csv = (path: string, params = {}) => t.url({ path, params: { ...params, format: 'csv' } })
    expect(csv('run/e2e', { repo: 'o/r', id: 1 })).toBe('/demo/run/e2e.csv')
    expect(csv('e2e/tests', { sort: 'flaky' })).toBe('/demo/e2e/tests.csv')
    expect(csv('e2e/history', { test: '../../x' })).toBe('/demo/e2e/history.csv')
    expect(csv('cost')).toBe('/demo/cost.csv')
  })

  it('serves the test profile from a fixture that reads whole', () => {
    stubLocation('?demo')
    const t = createTransport('demo')
    expect(t.url({ path: 'tests/profile', params: { repo: '', org: '', runs: 50 } })).toBe(
      '/demo/tests/profile.json',
    )
    const profile = readProfile(demoProfile)
    expect(profile.slowest.length).toBeGreaterThan(0)
    expect(profile.packages.reduce((a, p) => a + p.share, 0)).toBeCloseTo(1, 6)
  })
})

describe('detectMode', () => {
  it('serves sample data only when demo is explicit', async () => {
    stubLocation('?demo')
    const fetchSpy = vi.fn()
    vi.stubGlobal('fetch', fetchSpy)
    expect((await detectMode()).mode).toBe('demo')
    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it('serves the sample as a server that waits to be asked when the address says so', async () => {
    stubLocation('?demo&sync=on-demand')
    expect(await detectMode()).toMatchObject({ mode: 'demo', sync: 'on-demand' })
    stubLocation('?demo&sync=background')
    expect(await detectMode()).not.toHaveProperty('sync')
  })

  it('reads the server config', async () => {
    stubLocation('')
    vi.stubGlobal('fetch', async () => Response.json({ mode: 'server', repos: ['o/r'] }))
    expect(await detectMode()).toEqual({ mode: 'server', repos: ['o/r'] })
  })

  it('throws instead of falling back to demo when the server is down', async () => {
    stubLocation('')
    vi.stubGlobal('fetch', async () => {
      throw new TypeError('network')
    })
    await expect(detectMode()).rejects.toBeInstanceOf(ConfigUnavailableError)
  })

  it('throws on a 502', async () => {
    stubLocation('')
    vi.stubGlobal('fetch', async () => new Response('bad gateway', { status: 502 }))
    await expect(detectMode()).rejects.toMatchObject({ status: 502 })
  })

  it('throws on a body that is not a config', async () => {
    stubLocation('')
    vi.stubGlobal('fetch', async () => Response.json({ hello: 'world' }))
    await expect(detectMode()).rejects.toBeInstanceOf(ConfigUnavailableError)
  })
})
