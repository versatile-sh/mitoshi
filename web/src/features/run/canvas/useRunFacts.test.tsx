import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { beforeEach, describe, expect, it } from 'vite-plus/test'
import { createStore } from '../../../app/store'
import type { RunView } from '../../../model/types'
import type { JobCaches } from '../../performance/cacheUses'
import { runCacheApi } from '../../performance/runCacheApi'
import { job, view } from '../testViews'
import { graphApi } from './graphApi'
import { useRunFacts } from './useRunFacts'

const run = view([job({ id: 1 }), job({ id: 2 })])

const key = { repo: run.run.repo, id: run.run.id, attempt: run.run.attempt }

const links = { nodes: [], edges: [{ from: 'a', to: 'b' }] }

let store = createStore()

const cached = (jobId: number): JobCaches => ({ jobId, name: `job ${jobId}`, state: 'read', uses: [] })

const Cached = ({ of }: { of: RunView }) => (
  <p>
    {useRunFacts(of)
      .caches?.jobs.map((j) => j.name)
      .join()}
  </p>
)

const Told = ({ withCaches }: { withCaches: boolean }) => {
  const { graph, caches, ready } = useRunFacts(run, withCaches)
  return <p>{[ready ? 'draw' : 'wait', graph.edges.length, caches?.pending ?? 'no caches'].join(' ')}</p>
}

const told = (withCaches = true): string =>
  renderToStaticMarkup(
    <Provider store={store}>
      <Told withCaches={withCaches} />
    </Provider>,
  )

const learnLinks = () =>
  store.dispatch(
    graphApi.util.upsertQueryEntries([{ endpointName: 'runGraph', arg: { ...key, jobs: 2 }, value: links }]),
  )

const learnCaches = () =>
  store.dispatch(
    runCacheApi.util.upsertQueryEntries([
      { endpointName: 'runCache', arg: key, value: { jobs: [], pending: 0, reason: '' } },
    ]),
  )

beforeEach(() => {
  store = createStore()
})

describe('what a picture of a run waits for before it is drawn', () => {
  it('is both answers, so that nothing in it moves a moment later', () => {
    expect(told()).toBe('<p>wait 0 no caches</p>')
    learnLinks()
    expect(told()).toBe('<p>wait 1 no caches</p>')
    learnCaches()
    expect(told()).toBe('<p>draw 1 0</p>')
  })

  it('is the links alone where nobody asks about the caches', () => {
    expect(told(false)).toBe('<p>wait 0 no caches</p>')
    learnLinks()
    expect(told(false)).toBe('<p>draw 1 no caches</p>')
  })
})

describe('what the caches did in a run', () => {
  it('is told of the jobs that this attempt ran, not of those it took over', () => {
    store.dispatch(
      runCacheApi.util.upsertQueryEntries([
        {
          endpointName: 'runCache',
          arg: key,
          value: { jobs: [cached(1), cached(2)], pending: 0, reason: '' },
        },
      ]),
    )
    const shown = (of: RunView): string =>
      renderToStaticMarkup(
        <Provider store={store}>
          <Cached of={of} />
        </Provider>,
      )
    expect(shown(run)).toBe('<p>job 1,job 2</p>')
    expect(shown({ ...run, jobs: [job({ id: 1, kept: true }), job({ id: 2 })] })).toBe('<p>job 2</p>')
  })
})
