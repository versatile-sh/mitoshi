import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { api, setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { createStore } from '../../app/store'
import { readVariables } from '../../app/variables'
import { serveSamples, stopSamples } from '../../testing/samples'
import { repoRunsApi } from '../trends/api'
import { fleetApi, fleetListsApi } from './api'

const UPDATE = 'npm_and_yarn in /docs for glob - Update #1810799602'

const row = (id: number, workflow: string) => ({
  repo: 'o/a',
  id,
  attempt: 1,
  workflow,
  title: workflow,
  status: 'completed',
  created_at: '2026-12-18T10:00:00Z',
  duration_s: 60,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
})

describe('the runs of the app', () => {
  afterEach(() => {
    setTransport(createTransport('demo'))
    vi.unstubAllGlobals()
  })

  it('put the updates of Dependabot under one workflow and keep the title GitHub gave them', async () => {
    setTransport({ mode: 'server', url: ({ path }) => `http://127.0.0.1/${path}`, stream: () => null })
    vi.stubGlobal('fetch', async () => Response.json([row(1, UPDATE), row(2, 'ci')]))
    const { dispatch } = createStore()
    const one = await dispatch(api.endpoints.runs.initiate({ repo: 'o/a' }))
    const all = await dispatch(fleetApi.endpoints.fleet.initiate({ repos: ['o/a'] }))
    const ranged = await dispatch(
      repoRunsApi.endpoints.repoRuns.initiate({ repo: 'o/a', since: '2026-12-01T00:00:00Z' }),
    )
    for (const runs of [one.data, all.data?.runs, ranged.data]) {
      expect(runs?.map((r) => r.workflow).toSorted()).toEqual(['Dependabot', 'ci'])
      expect(runs?.find((r) => r.id === 1)?.title).toBe(UPDATE)
    }
  })
})

describe('the list of runs over every repository', () => {
  const ask = {
    org: 'acme',
    followed: 1000,
    vars: readVariables('?var-workflow=CI&var-workflow=Release&var-ref=pr'),
    status: 'all',
    search: '',
    limit: 100,
  } as const

  afterEach(stopSamples)

  it('is one request, with the filters of the address in it', async () => {
    const asked: { path: string; params: unknown }[] = []
    setTransport({
      mode: 'server',
      url: ({ path, params }) => {
        asked.push({ path, params })
        return `http://127.0.0.1/${path}`
      },
      stream: () => null,
    })
    vi.stubGlobal('fetch', async () =>
      Response.json({ runs: [row(1, 'CI')], total: 38_211, in_range: 38_211 }),
    )
    const { dispatch } = createStore()
    const { data } = await dispatch(
      fleetListsApi.endpoints.runsPage.initiate({ ...ask, since: '7d', status: 'failed', search: 'cart' }),
    )
    expect(data?.total).toBe(38_211)
    expect(asked).toEqual([
      {
        path: 'fleet/runs',
        params: {
          org: 'acme',
          since: '7d',
          until: undefined,
          repo: [],
          workflow: ['CI', 'Release'],
          branch: [],
          event: [],
          actor: [],
          ref: ['pr'],
          status: 'failed',
          q: 'cart',
          limit: 100,
        },
      },
    ])
  })

  it('has filters that offer what the picked repositories ran, asked for with their names', async () => {
    const asked: { path: string; params: unknown }[] = []
    setTransport({
      mode: 'server',
      url: ({ path, params }) => {
        asked.push({ path, params })
        return `http://127.0.0.1/${path}`
      },
      stream: () => null,
    })
    vi.stubGlobal('fetch', async () => Response.json({ workflow: { options: ['CI'], total: 1 } }))
    const { dispatch } = createStore()
    const { data } = await dispatch(
      fleetListsApi.endpoints.runsFilters.initiate({
        org: 'acme',
        followed: 1000,
        picked: ['acme/orders-api'],
        search: 'c',
      }),
    )
    expect(data?.options.workflow).toEqual(['CI'])
    expect(asked).toEqual([
      { path: 'fleet/options', params: { org: 'acme', repo: ['acme/orders-api'], q: 'c' } },
    ])
  })

  it('comes from the runs of the sample data where there is no server', async () => {
    serveSamples()
    const store = createStore()
    const all = { ...ask, vars: readVariables('') }
    const page = await store.dispatch(fleetListsApi.endpoints.runsPage.initiate(all))
    const filters = await store.dispatch(
      fleetListsApi.endpoints.runsFilters.initiate({ org: '', followed: 9, picked: [], search: '' }),
    )
    expect(page.data?.runs).toHaveLength(100)
    expect(page.data?.total).toBeGreaterThan(100)
    expect(filters.data?.options.event).toContain('push')
    const asked = Object.values(store.getState().api.queries).flatMap((q) => q?.endpointName ?? [])
    expect(asked.toSorted()).toEqual(['fleet', 'runsFilters', 'runsPage'])
  })
})
