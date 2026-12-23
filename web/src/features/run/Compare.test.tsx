import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { RunView } from '../../model/types'
import { Compare, Comparison } from './Compare'
import css from './compare.css?raw'
import { job, view } from './testViews'

vi.stubGlobal('location', { pathname: '/', search: '' })

const drawn = (props: { view: RunView; baseline: number | undefined; reading: boolean }): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <Compare {...props} />
    </Provider>,
  )

const words = (html: string): string =>
  html
    .replace(/<[^>]*>/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()

const rowsOf = (html: string): string[] =>
  (html.match(/<tr class="cmp-job"[^]*?<\/tr>/g) ?? []).map((row) => words(row))

describe('Comparison', () => {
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

  it('begins with the answer in words, inside a panel that reaches the bottom', () => {
    expect(html).toContain('data-panel-size="fill"')
    expect(html).toMatch(/<p class="cmp-words">[^<]*Passed only in attempt.3: test\./)
  })

  it('shows both times, the change and both waits of a job', () => {
    expect(rowsOf(html)[0]).toBe('test Flaky 10s 4s −6s waited 2s → 5s')
  })

  it('names the attempt of a job that the other one does not have', () => {
    expect(rowsOf(html).slice(1).join(' | ')).toMatch(/old Only in attempt 1 .*new Only in attempt 3/)
  })

  it('says of a job that it did not run again, in place of a time that is not its own', () => {
    const again = view([job({ name: 'test', kept: true, queue_s: 0, duration_s: 0 })], 'completed')
    again.run.attempt = 2
    const was = view([job({ name: 'test', queue_s: 2 })], 'completed')
    const [row] = rowsOf(renderToStaticMarkup(<Comparison a={was} b={again} now={0} />))
    expect(row).toBe('test 10s not run again – waited 2s')
  })

  it('names the bars where the head of the table has no room', () => {
    expect(html).toMatch(/<p class="cmp-legend" aria-hidden="true">/)
    expect(css).toMatch(/@container cmp \(max-width: 52rem\) \{\s*\.cmp-legend \{\s*display: flex/)
  })
})

describe('Compare', () => {
  const b = view([])
  b.run.attempt = 2

  it('draws the lines of a panel while the other attempt is read', () => {
    expect(drawn({ view: b, baseline: 1, reading: false })).toContain('Loading')
    expect(drawn({ view: b, baseline: undefined, reading: true })).toContain('Loading')
  })

  it('says of a run with one attempt what a second one would show', () => {
    const html = drawn({ view: b, baseline: undefined, reading: false })
    expect(html).toContain('This run has one attempt')
    expect(html).not.toContain('Loading')
  })
})
