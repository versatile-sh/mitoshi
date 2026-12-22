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

const row = (c: RepoCardData): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <table>
        <tbody>
          <RepoSummary card={c} layout="compact" />
        </tbody>
      </table>
    </Provider>,
  )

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

describe('RepoSummary of a repository Mitoshi has not read', () => {
  it('says so in place of its runs', () => {
    expect(row({ ...blank, unread: 'pending' })).toContain('Reading')
    expect(row({ ...blank, unread: 'refused' })).toContain('Not read')
  })

  it('shows no zero that nobody counted', () => {
    const html = row({ ...blank, runs: 0, unread: 'refused' })
    expect(html).not.toMatch(/>0</)
    expect(html).not.toContain('No runs yet')
  })
})
