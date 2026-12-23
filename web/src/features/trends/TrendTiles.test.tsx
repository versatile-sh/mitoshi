import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { bucketsFor, summarize, type Summary } from './derive'
import { TrendTiles, type TrendTilesProps } from './TrendTiles'

vi.stubGlobal('location', { pathname: '/', search: '' })

const empty = summarize([])

const render = (
  summary: Summary,
  jobsPending: boolean,
  fleet: Pick<TrendTilesProps, 'fleetTotals' | 'repos'> = {},
): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <TrendTiles
        runs={[]}
        summary={summary}
        previous={null}
        frame={bucketsFor([], { kind: 'preset', preset: '7d' }, false, 0)}
        jobsPending={jobsPending}
        {...fleet}
      />
    </Provider>,
  )

describe('TrendTiles', () => {
  it('gives the four figures of the first row one shape, measured or not', () => {
    const quiet = render(empty, true).match(/class="spark is-quiet"/g)
    expect(quiet).toHaveLength(4)
  })

  describe('when no run has a wait or a cost', () => {
    it('says so once the jobs were read', () => {
      const html = render(empty, false)
      expect(html).toContain('No wait was reported')
      expect(html).toContain('No run has a price')
      expect(html).not.toContain('Reading the jobs')
    })

    it('says that the jobs are still being read until then', () => {
      const html = render(empty, true)
      expect(html).toContain('Reading the jobs…')
      expect(html).not.toContain('No wait was reported')
      expect(html).not.toContain('No run has a price')
    })
  })

  describe('when some jobs were read and others were not', () => {
    it('shows the figures it has', () => {
      const html = render({ ...empty, queueP50: 12, costUsd: 0.5 }, true)
      expect(html).toContain('Runs with a price, in USD')
      expect(html).toContain('Of the runs that waited')
      expect(html).not.toContain('Reading the jobs')
    })
  })

  describe('when the figures are those of the whole fleet', () => {
    const measured = { ...empty, queueP50: 12, costUsd: 0.5 }

    it('says that they are about every repository', () => {
      const html = render(measured, false, { fleetTotals: true, repos: 2 })
      expect(html).toContain('In every repository')
      expect(html).toContain('Every repository, in USD')
    })

    it('does not say so of one alone', () => {
      expect(render(measured, false, { fleetTotals: true, repos: 1 })).not.toMatch(/every repository/i)
    })
  })
})
