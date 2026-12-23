import { readFileSync } from 'node:fs'
import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { createStore } from '../../app/store'
import { e2eApi } from './e2eApi'
import { readHistory } from './read'
import { HistoryPane, TestHistory } from './TestHistory'
import type { E2EHistory, PastResult } from './types'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

beforeEach(() => {
  vi.stubGlobal('location', { pathname: '/', search: '' })
})

afterEach(() => {
  setTransport(createTransport('demo'))
  vi.unstubAllGlobals()
})

const sample = readHistory(
  JSON.parse(
    readFileSync(
      new URL('../../../public/demo/e2e/history/ea9c3f6d3e0c34f917334f1b7ab7a895.json', import.meta.url),
      'utf8',
    ),
  ),
)

const asked = { repo: sample.repo, test: sample.test.id }

const drawFrom = (store: ReturnType<typeof createStore>): string =>
  renderToStaticMarkup(
    <Provider store={store}>
      <TestHistory {...asked} />
    </Provider>,
  )

const draw = async (change: Partial<E2EHistory> = {}): Promise<string> => {
  const store = createStore()
  await store.dispatch(e2eApi.util.upsertQueryData('e2eHistory', asked, { ...sample, ...change }))
  return drawFrom(store)
}

const drawMissing = async (mode: 'demo' | 'server', answer: Response): Promise<string> => {
  vi.stubGlobal('fetch', () => Promise.resolve(answer))
  const base = createTransport(mode)
  setTransport({ ...base, url: (route) => `http://127.0.0.1${base.url(route)}` })
  const store = createStore()
  await store.dispatch(e2eApi.endpoints.e2eHistory.initiate(asked))
  return drawFrom(store)
}

const skipped = sample.results.map((r): PastResult => ({ ...r, outcome: 'skipped', duration_ms: 0 }))
const silent = sample.results.map((r): PastResult => ({ ...r, retries: null }))
const retried = sample.results.map((r): PastResult => ({ ...r, outcome: 'flaky', retries: 1 })).slice(0, 1)

const pane = async (read: boolean, onClose?: () => void): Promise<string> => {
  const store = createStore()
  if (read) await store.dispatch(e2eApi.util.upsertQueryData('e2eHistory', asked, sample))
  return renderToStaticMarkup(
    <Provider store={store}>
      <HistoryPane
        {...asked}
        known={{ ...sample.test, title_path: ['Cart', 'known from its row'] }}
        fleet
        to={(t) => `/tests?open=${t.id}`}
        onClose={onClose}
      />
    </Provider>,
  )
}

describe('the history of a test', () => {
  it('says since when it fails, draws every result and lists each one', async () => {
    const out = await draw()
    expect(out).toContain('Failing since')
    expect(out.match(/e2e-strip-run is-/g)).toHaveLength(sample.results.length)
    const list = out.slice(out.indexOf('Every result of this test'))
    expect(list.match(/<tr/g)).toHaveLength(sample.results.length + 1)
  })

  it('compares projects only where there is more than one', async () => {
    expect(await draw()).toContain('Projects compared')
    expect(await draw({ projects: sample.projects.slice(0, 1) })).not.toContain('Projects compared')
  })

  it('says why a test has none: the sample keeps only some, a server has never seen it', async () => {
    const page = new Response('not found', { status: 404 })
    expect(await drawMissing('demo', page)).toContain('The sample data holds the history of some tests only.')
    const problem = Response.json({ code: 'not_found', title: 'Not found', status: 404 }, { status: 404 })
    expect(await drawMissing('server', problem)).toContain('It may have been renamed')
  })

  it('gives results that never ran no duration and no scale', async () => {
    const out = await draw({ results: skipped, first_failing: null })
    expect(out).toContain('e2e-strip is-timeless')
    expect(out).not.toMatch(/>\d+ms</)
    expect(out).toContain('Not failing')
  })
})

describe('the attempts of the past results', () => {
  it('have a column only when a report told them', async () => {
    expect(await draw({ results: silent })).not.toContain('>Attempts<')
    const out = await draw({ results: [...retried, ...silent.slice(1)] })
    expect(out).toContain('>Attempts<')
    expect(out).toMatch(/data-label="Attempts"[^>]*>2</)
  })
})

describe('the history of a test beside the list it was opened in', () => {
  it('is named from its row before the results are read', async () => {
    const out = await pane(false)
    expect(out).toContain('known from its row')
    expect(out).not.toContain('Failing since')
  })

  it('says when it failed last, in which run and on which branch', async () => {
    const last = sample.results.find((r) => r.outcome === 'failed')
    const out = await pane(true)
    expect(out).toContain('Last failed')
    expect(out).toContain(`/run/${sample.repo}/${last?.run_id}/${last?.run_attempt}?tab=tests&amp;test=`)
    expect(out).toContain(`on ${last?.branch}`)
  })

  it('opens the same test of another project in its own place, and has a close button over the list only', async () => {
    const out = await pane(true)
    const other = sample.projects.find((p) => p.id !== sample.test.id)
    expect(out).toContain(`/tests?open=${other?.id}`)
    expect(out).not.toContain('Close the test')
    expect(await pane(true, () => {})).toContain('Close the test')
  })
})
