import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { createStore } from '../../app/store'
import { compareApi } from './compareApi'
import { e2eApi } from './e2eApi'

const key = { repo: 'o/r', id: 71, attempt: 1 }

const failed = (failure: string) => ({
  id: 'a',
  spec: 'a.spec.ts',
  project: 'chromium',
  title_path: ['a'],
  outcome: 'failed',
  failure,
})

const report = (failure: string) => ({
  repo: 'o/r',
  run_id: 71,
  run_attempt: 1,
  runs: [{ framework: 'playwright', tests: [failed(failure)] }],
})

const comparison = {
  ...report('new'),
  runs: [{ framework: 'playwright', failed: { new: { count: 1, tests: [failed('new')] } } }],
}

const load = async (reports: string[]) => {
  const asked: string[] = []
  const left = [...reports]
  setTransport({ mode: 'server', url: ({ path }) => `http://127.0.0.1/${path}`, stream: () => null })
  vi.stubGlobal('fetch', async ({ url }: Request) => {
    const path = new URL(url).pathname
    asked.push(path)
    return Response.json(path === '/run/e2e' ? report(left.shift() ?? '') : comparison)
  })
  const store = createStore()
  await store.dispatch(e2eApi.endpoints.e2eReport.initiate(key))
  await store.dispatch(compareApi.endpoints.e2eComparison.initiate(key))
  await Promise.all(store.dispatch(e2eApi.util.getRunningQueriesThunk()))
  const shown = e2eApi.endpoints.e2eReport.select(key)(store.getState()).data
  return { asked, mark: shown?.runs[0]?.tests[0]?.failure }
}

describe('the comparison of a run beside its report', () => {
  afterEach(() => {
    setTransport(createTransport('demo'))
    vi.unstubAllGlobals()
  })

  it('asks for the report again when its marks are older than the base', async () => {
    expect(await load(['unknown', 'new'])).toEqual({
      asked: ['/run/e2e', '/run/e2e/compare', '/run/e2e'],
      mark: 'new',
    })
  })

  it('leaves a report alone that says the same', async () => {
    expect(await load(['new'])).toEqual({ asked: ['/run/e2e', '/run/e2e/compare'], mark: 'new' })
  })
})
