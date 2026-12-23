import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ShownPlaceProvider } from '../../../app/route'
import { createStore } from '../../../app/store'
import { createExternalStore } from '../../../lib/externalStore'
import { runCacheApi } from '../../performance/runCacheApi'
import { job, view } from '../testViews'
import { JobCanvas } from './Canvas'
import { graphApi } from './graphApi'
import type { Flow } from './layout'

vi.mock(import('./stage'), async (load) => {
  const { createStage } = await load()
  return { createStage: () => ({ ...createStage(), flow: createExternalStore<Flow | null>('across') }) }
})

vi.stubGlobal('location', { pathname: '/run/o/r/1/1', search: '' })

const LEGS = 20

const run = view(
  Array.from({ length: LEGS }, (_, i) => job({ id: i + 1, name: `race (${i})`, group: 'race' })),
  'completed',
)

const key = { repo: run.run.repo, id: run.run.id, attempt: run.run.attempt }

const known = () => {
  const store = createStore()
  store.dispatch(
    graphApi.util.upsertQueryEntries([
      { endpointName: 'runGraph', arg: { ...key, jobs: LEGS }, value: { nodes: [], edges: [] } },
    ]),
  )
  store.dispatch(
    runCacheApi.util.upsertQueryEntries([
      { endpointName: 'runCache', arg: key, value: { jobs: [], pending: 0, reason: '' } },
    ]),
  )
  return store
}

const drawn = (canvas: ReactNode, query = ''): string =>
  renderToStaticMarkup(
    <Provider store={known()}>
      <ShownPlaceProvider value={`/run/o/r/1/1?tab=canvas${query}`}>{canvas}</ShownPlaceProvider>
    </Provider>,
  )

const rowsIn = (out: string): number => out.match(/data-leg=/g)?.length ?? 0

const quiet = () => undefined

describe('the canvas of a run', () => {
  it('starts with a large matrix folded', () => {
    const out = drawn(<JobCanvas view={run} picked={null} onPick={quiet} />)
    expect(out).toContain('Show all 20 jobs')
    expect(rowsIn(out)).toBe(0)
  })

  it('opens the matrix that the address of the run names', () => {
    const out = drawn(<JobCanvas view={run} picked={null} onPick={quiet} />, '&open=race')
    expect(out).toContain('Fold these jobs')
    expect(rowsIn(out)).toBe(LEGS)
  })

  it('takes its open groups from a page that holds them itself, such as a pull request', () => {
    const none = <JobCanvas view={run} picked={null} onPick={quiet} groups={{ open: [], shut: [] }} />
    const one = <JobCanvas view={run} picked={null} onPick={quiet} groups={{ open: ['race'], shut: [] }} />
    expect(rowsIn(drawn(none, '&open=race'))).toBe(0)
    expect(rowsIn(drawn(one))).toBe(LEGS)
  })

  it('carries the name and the actions that its page gives it', () => {
    const out = drawn(
      <JobCanvas
        view={run}
        picked={null}
        onPick={quiet}
        title="ci #12"
        actions={<a href="/x">Open run</a>}
      />,
    )
    expect(out).toContain('ci #12')
    expect(out).toContain('Open run')
    expect(out).not.toContain('What each job waits for')
  })
})
