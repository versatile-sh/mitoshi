import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ShownPlaceProvider } from '../../../app/route'
import { createStore } from '../../../app/store'
import { createExternalStore } from '../../../lib/externalStore'
import { runCacheApi } from '../../performance/runCacheApi'
import type { RunView } from '../../../model/types'
import { job, view } from '../testViews'
import { JobCanvas } from './Canvas'
import { graphApi } from './graphApi'
import { NO_GRAPH, type RunGraph } from './graph'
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

const known = (jobs: number, graph: RunGraph, attempt: number) => {
  const store = createStore()
  const arg = { ...key, attempt }
  store.dispatch(
    graphApi.util.upsertQueryEntries([{ endpointName: 'runGraph', arg: { ...arg, jobs }, value: graph }]),
  )
  store.dispatch(
    runCacheApi.util.upsertQueryEntries([
      { endpointName: 'runCache', arg, value: { jobs: [], pending: 0, reason: '' } },
    ]),
  )
  return store
}

const drawn = (canvas: ReactNode, query = '', jobs = LEGS, graph = NO_GRAPH, attempt = 1): string =>
  renderToStaticMarkup(
    <Provider store={known(jobs, graph, attempt)}>
      <ShownPlaceProvider value={`/run/o/r/1/1?tab=canvas${query}`}>{canvas}</ShownPlaceProvider>
    </Provider>,
  )

const rowsIn = (out: string): number => out.match(/data-leg=/g)?.length ?? 0

const quiet = () => undefined

const ended = { conclusion: 'success', started_at: '2026-08-16T10:00:00Z' } as const

describe('the canvas of a run', () => {
  it('starts with a large matrix folded', () => {
    const out = drawn(<JobCanvas view={run} picked={null} onPick={quiet} />)
    expect(out).toContain('Show all 20 jobs')
    expect(rowsIn(out)).toBe(0)
  })

  it('says of a job that was not run again how long it took, and in which attempt', () => {
    const jobs = [
      job({ id: 1, name: 'build', kept: true, ...ended, completed_at: '2026-08-16T10:00:13Z' }),
      job({ id: 2, name: 'check', duration_s: 8, ...ended }),
    ]
    const again = view(jobs, 'completed')
    const second = { ...again, run: { ...again.run, attempt: 2 } }
    const out = drawn(<JobCanvas view={second} picked={null} onPick={quiet} />, '', 2, NO_GRAPH, 2)
    expect(out).toContain('13s in attempt\u00a01')
    expect(out.match(/in attempt/g)?.length).toBe(2)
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

  it('names the longest path among its colours only while a link is drawn as a part of it', () => {
    const names = ['build', 'test', 'deploy']
    const chain: RunGraph = {
      nodes: names.map((id, i) => ({ id, jobs: [i + 1], group: '' })),
      edges: [
        { from: 'build', to: 'test' },
        { from: 'build', to: 'deploy' },
      ],
    }
    const legendOf = (last: RunView['run']['status']): string => {
      const jobs = names.map((name, i) =>
        job({ id: i + 1, name, critical: i !== 1, status: i === 2 ? last : 'completed' }),
      )
      const canvas = <JobCanvas view={view(jobs, last)} picked={null} onPick={quiet} />
      return drawn(canvas, '', names.length, chain).split('strip-legend').at(-1) ?? ''
    }
    expect(legendOf('completed')).toContain('Longest path')
    expect(legendOf('in_progress')).not.toContain('Longest path')
  })
})
