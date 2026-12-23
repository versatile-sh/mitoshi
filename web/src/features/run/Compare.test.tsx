import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { Compare, Comparison } from './Compare'
import { job, view } from './testViews'

vi.stubGlobal('location', { pathname: '/', search: '' })

describe('Comparison', () => {
  it('shows both timings, queue, outcome changes and one-sided jobs in a bounded panel', () => {
    const a = view(
      [job({ name: 'test', conclusion: 'failure', queue_s: 2 }), job({ name: 'old' })],
      'completed',
    )
    const b = view(
      [job({ name: 'test', conclusion: 'success', duration_s: 4, queue_s: 5 }), job({ name: 'new' })],
      'completed',
    )
    b.run.attempt = 3
    const html = renderToStaticMarkup(<Comparison a={a} b={b} now={0} />)
    expect(html).toContain('data-panel-size="fill"')
    expect(html).toContain('Failed → Succeeded')
    expect(html).toContain('2s → 5s')
    expect(html).toContain('−6s')
    expect(html).toContain('Only #1')
    expect(html).toContain('Only #3')
    expect(html).toContain('Sort jobs')
  })

  it('keeps an empty run distinct from a loading baseline', () => {
    const b = view([])
    b.run.attempt = 2
    const loading = renderToStaticMarkup(
      <Provider store={createStore()}>
        <Compare view={b} baseline={1} />
      </Provider>,
    )
    expect(loading).toContain('Loading')
    expect(loading).not.toContain('No jobs')
    const empty = renderToStaticMarkup(<Comparison a={view([])} b={b} now={0} />)
    expect(empty).toContain('No jobs in either attempt')
    expect(empty).toContain('Counts include finished jobs only')
  })
})
