import { readFileSync } from 'node:fs'
import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { e2eApi } from './e2eApi'
import { readHistory } from './read'
import { TestHistory } from './TestHistory'
import type { E2EHistory, PastResult } from './types'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

beforeEach(() => {
  vi.stubGlobal('location', { pathname: '/', search: '' })
})

const sample = readHistory(
  JSON.parse(
    readFileSync(
      new URL('../../../public/demo/e2e/history/ea9c3f6d3e0c34f917334f1b7ab7a895.json', import.meta.url),
      'utf8',
    ),
  ),
)

const draw = async (change: Partial<E2EHistory> = {}): Promise<string> => {
  const store = createStore()
  const asked = { repo: sample.repo, test: sample.test.id }
  await store.dispatch(e2eApi.util.upsertQueryData('e2eHistory', asked, { ...sample, ...change }))
  return renderToStaticMarkup(
    <Provider store={store}>
      <TestHistory {...asked} />
    </Provider>,
  )
}

const skipped = sample.results.map((r): PastResult => ({ ...r, outcome: 'skipped', duration_ms: 0 }))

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

  it('gives results that never ran no duration and no scale', async () => {
    const out = await draw({ results: skipped, first_failing: null })
    expect(out).toContain('e2e-strip is-timeless')
    expect(out).not.toMatch(/>\d+ms</)
    expect(out).toContain('Not failing')
  })
})
