import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { Conclusion, RunSummary } from '../../model/types'
import { FailureSourcesPanel } from './FailureSourcesPanel'
import { runOf } from './fixture'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.mock('../../lib/externalStore', async (original) => ({
  ...(await original<typeof import('../../lib/externalStore')>()),
  useExternalStore: <T,>(store: { get: () => T }) => store.get(),
}))

vi.stubGlobal('location', { hash: '', search: '' })

const run = (repo: string, conclusion: Conclusion) => runOf({ repo, conclusion })

const html = (runs: RunSummary[], loading = false): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <FailureSourcesPanel id="t" runs={runs} loading={loading} stale={false} error={null} />
    </Provider>,
  )

describe('FailureSourcesPanel', () => {
  it('splits the failures by repository and links each to its failures tab', () => {
    const out = html([
      run('o/a', 'failure'),
      run('o/a', 'failure'),
      run('o/b', 'timed_out'),
      run('o/b', 'success'),
    ])
    expect(out).toContain('Failed runs by repository: o/a 2 failed (67%), o/b 1 failed (33%)')
    expect(out).toContain('href="#/r/o/a/failures"')
    expect(out).toContain('<span class="donut-big mono">3</span><span class="donut-cap">failed</span>')
  })

  it('says so when nothing failed', () => {
    expect(html([run('o/a', 'success')])).toContain('No failed runs in this range')
  })

  it('keeps the chart box while loading', () => {
    expect(html([], true)).toContain('donut-skeleton')
  })
})
