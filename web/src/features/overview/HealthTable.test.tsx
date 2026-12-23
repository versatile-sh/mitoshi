import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { OrgScope } from '../../ui'
import type { HistoryWindow, RepoHistory } from '../repos/history'
import { runAt } from '../repos/runAt.fixture'
import type { RepoCardData } from './types'
import { HealthTable } from './HealthTable'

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

const days: HistoryWindow = { since: '2026-12-15T00:00:00Z', slot_s: 86_400, slots: 2 }

const ran = (finished: number, failed: number): RepoHistory => ({
  finished: [0, finished],
  failed: [0, failed],
  p50_s: [null, 125],
  main: { workflow: 'ci', runs: finished, p50_s: 125 },
})

const card = (over: Partial<RepoCardData> = {}): RepoCardData => ({
  ...blank,
  runs: 13,
  success_rate_7d: 100,
  p50_duration_s: 9,
  last_run: runAt(new Date(Date.now() - 5 * 60 * 1000).toISOString()),
  history: ran(13, 5),
  ...over,
})

const row = (c: RepoCardData, org = ''): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <OrgScope.Provider value={org}>
        <HealthTable repos={[c]} window={days} />
      </OrgScope.Provider>
    </Provider>,
  )

describe('HealthTable', () => {
  it('is one line for each repository, under a head', () => {
    const html = row(card())
    expect(html.match(/<tr>/g)).toHaveLength(2)
    expect(html.match(/<td/g)).toHaveLength(html.match(/<th /g)?.length ?? 0)
  })

  it('shows whose repository it is only where there is more than one owner', () => {
    expect(row(card())).toContain('class="avatar')
    expect(row(card(), 'acme')).not.toContain('class="avatar')
  })

  it('says why, and cuts the name of the workflow before what happened to it', () => {
    const why = { rule: 'red', workflow: 'release-every-package', runs: 3 } as const
    expect(row(card({ reason: why }))).toContain(
      '<span class="clip">release-every-package</span><span class="hm-reason-what">broke and is still red, 3 red runs</span>',
    )
  })

  it('names the repository in a clipped link and never in a native title', () => {
    const html = row(card())
    expect(html).toContain('class="route-link clip hm-name hm-strong row-link"')
    expect(html).not.toContain('title="')
  })

  it('counts one set of runs in every figure, whatever the default branch did', () => {
    const html = row(card())
    expect(html).toContain('data-label="Runs">13<')
    expect(html).toContain('aria-label="13 finished runs, 5 failed"')
    expect(html).toContain('col-num mono is-bad" data-label="Failed">5<')
    expect(html).toContain('col-num mono is-bad" data-label="Success">62%<')
    expect(html).toContain('data-label="Duration">2m 05s<')
  })

  it('says of how many runs when not all of them count', () => {
    expect(row(card({ runs: 82 }))).toContain('>13 <span class="muted">of 82</span>')
  })

  it('keeps a quiet zero and a dash for what is unknown', () => {
    const html = row(blank)
    expect(html).toContain('col-num mono muted" data-label="Failed">0<')
    expect(html).toContain('col-num mono muted" data-label="Success">–<')
    expect(html).toContain('<span class="muted">–</span>')
  })

  it('shows the age of the last run as a link, or a dash without one', () => {
    expect(row(card())).toContain('class="route-link goes"')
    expect(row(blank)).not.toContain('goes')
  })

  it('names the branch that its health is about', () => {
    const reason = { rule: 'passing', branch: 'main', runs: 1, of: 1 } as const
    expect(row(card({ health: 'ok', reason }))).toContain('The last run on main passed')
  })
})

describe('HealthTable with a repository Mitoshi has not read', () => {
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
