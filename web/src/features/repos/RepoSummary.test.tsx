import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { RepoCardData } from '../overview/types'
import { runAt } from './runAt.fixture'
import { RepoSummary } from './RepoSummary'

const blank: RepoCardData = {
  repo: 'acme/pipelines',
  provider: 'github',
  default_branch: 'main',
  health: 'failing',
  running: 0,
  queued: 0,
  failed_24h: 0,
  success_rate_7d: null,
  p50_duration_s: null,
  p50_trend_pct: null,
  open_prs: 0,
  sparkline: [],
}

const card = (over: Partial<RepoCardData> = {}): RepoCardData => ({
  ...blank,
  failed_24h: 3,
  runs: 42,
  success_rate_7d: 61.5,
  p50_duration_s: 125,
  last_run: runAt(new Date(Date.now() - 5 * 60 * 1000).toISOString()),
  sparkline: [
    { run_id: 1, duration_s: 60, conclusion: 'success' },
    { run_id: 2, duration_s: 90, conclusion: 'failure' },
  ],
  ...over,
})

const render = (c: RepoCardData, layout: 'row' | 'compact'): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <table>
        <tbody>
          <RepoSummary card={c} layout={layout} />
        </tbody>
      </table>
    </Provider>,
  )

const row = (c: RepoCardData): string => render(c, 'compact')

describe('RepoSummary compact', () => {
  it('is one table row with a cell for each figure', () => {
    const html = row(card())
    expect(html.match(/<tr>/g)).toHaveLength(1)
    expect(html.match(/<td/g)).toHaveLength(7)
  })

  it('names the repository in a clipped link and never in a native title', () => {
    const html = row(card())
    expect(html).toContain('class="route-link clip hm-name hm-strong row-link"')
    expect(html).not.toContain('title="')
  })

  it('marks failures and a low success rate with a tone', () => {
    const html = row(card())
    expect(html).toContain('col-num mono is-bad" data-label="Failed 24 h">3<')
    expect(html).toContain('col-num mono is-bad" data-label="Success 7 d">62%<')
  })

  it('keeps a quiet zero and a dash for what is unknown', () => {
    const html = row(blank)
    expect(html).toContain('col-num mono muted" data-label="Failed 24 h">0<')
    expect(html).toContain('data-label="Runs">–<')
    expect(html).toContain('<span class="muted">–</span>')
  })

  it('shows the age of the last run as a link, or a dash without one', () => {
    expect(row(card())).toContain('class="route-link hm-age"')
    expect(row(blank)).not.toContain('hm-age')
  })

  it('describes the sparkline by outcome', () => {
    expect(row(card())).toContain('aria-label="Last 2 runs: 1 passed, 1 failed"')
  })
})

describe('RepoSummary row', () => {
  it('names the repository in a clipped link and never in a native title', () => {
    const html = render(card(), 'row')
    expect(html).toContain('class="route-link clip rp-repo row-link"')
    expect(html).not.toContain('title="acme/pipelines"')
  })

  it('carries the health twice, as a dot and as a label, for the container to choose between', () => {
    const html = render(card({ health: 'warn' }), 'row')
    expect(html).toContain('class="rp-health-dot"')
    expect(html).toContain('aria-label="Health: Needs attention"')
    expect(html).toContain('class="rp-health-badge"')
    expect(html).toContain('>Needs attention</span>')
  })
})
