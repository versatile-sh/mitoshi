import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { Conclusion, RunSummary } from '../../model/types'
import { runOf } from './fixture'
import { OutcomesPanel } from './OutcomesPanel'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.mock('../../lib/externalStore', async (original) => ({
  ...(await original<typeof import('../../lib/externalStore')>()),
  useExternalStore: <T,>(store: { get: () => T }) => store.get(),
}))

vi.stubGlobal('location', { hash: '', search: '' })

const run = (id: number, conclusion: Conclusion, status: RunSummary['status'] = 'completed') =>
  runOf({ id, conclusion, status })

const html = (node: React.ReactNode): string =>
  renderToStaticMarkup(<Provider store={createStore()}>{node}</Provider>)

describe('OutcomesPanel', () => {
  it('draws the donut with a label that names each outcome and links the filterable ones', () => {
    const out = html(
      <OutcomesPanel
        id="t"
        loading={false}
        stale={false}
        runs={[run(1, 'success'), run(2, 'success'), run(3, 'failure'), run(4, 'cancelled')]}
      />,
    )
    expect(out).toContain('Run outcomes: Passed 2 runs (50%), Failed 1 runs (25%), Cancelled 1 runs (25%)')
    expect(out).toContain('href="#/runs?status=success"')
    expect(out).toContain('href="#/runs?status=failed"')
    expect(out).toContain('<span class="donut-big mono">4</span><span class="donut-cap">runs</span>')
  })

  it('opens the repository runs when scoped to one', () => {
    const out = html(
      <OutcomesPanel id="t" loading={false} stale={false} repo="o/r" runs={[run(1, 'failure')]} />,
    )
    expect(out).toContain('href="#/r/o/r/runs?status=failed"')
  })

  it('keeps the chart box while loading', () => {
    const out = html(<OutcomesPanel id="t" loading stale={false} runs={[]} />)
    expect(out).toContain('donut-skeleton')
  })

  it('says so when no run started in the range', () => {
    expect(html(<OutcomesPanel id="t" loading={false} stale={false} runs={[]} />)).toContain(
      'No runs in this range',
    )
  })
})
