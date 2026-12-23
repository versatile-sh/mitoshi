import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { api, setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { createStore } from '../../app/store'
import { repoRunsApi } from '../trends/api'
import { fleetApi } from './api'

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
      expect(runs?.map((r) => r.workflow).toSorted()).toEqual(['Dependabot · npm', 'ci'])
      expect(runs?.find((r) => r.id === 1)?.title).toBe(UPDATE)
    }
  })
})
