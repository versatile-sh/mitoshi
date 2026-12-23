import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { RepoCardData } from '../overview/types'
import { runAt } from './runAt.fixture'
import type { HistoryWindow } from './history'
import { RepoRow } from './RepoRow'

const NOW = Date.parse('2026-12-18T12:00:00Z')
const days: HistoryWindow = { since: '2026-12-15T00:00:00Z', slot_s: 86_400, slots: 4 }

const blank: RepoCardData = {
  repo: 'acme/pipelines',
  provider: 'github',
  default_branch: 'main',
  health: 'unknown',
  running: 0,
  queued: 0,
  failed_24h: 0,
  success_rate_7d: null,
  p50_duration_s: null,
  p50_trend_pct: null,
  open_prs: 0,
  sparkline: [],
}

const history = {
  finished: [1, 0, 2, 3],
  failed: [0, 0, 1, 1],
  p50_s: [500, null, 520, 600],
  main: { workflow: 'ci', runs: 6, p50_s: 550, before_s: 500, after_s: 600 },
}

const busy: RepoCardData = {
  ...blank,
  health: 'failing',
  reason: { rule: 'red', branch: 'main', workflow: 'ci', runs: 2, since: '2026-12-18T10:00:00Z' },
  runs: 42,
  running: 1,
  queued: 2,
  success_rate_7d: 61.5,
  open_prs: 3,
  last_run: { ...runAt('2026-12-18T11:00:00Z'), title: 'Fix <b>it</b>' },
  history,
}

const row = (card: RepoCardData): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <table>
        <tbody>
          <RepoRow card={card} window={days} per="By day" now={NOW} />
        </tbody>
      </table>
    </Provider>,
  )

const cell = (html: string, label: string): string =>
  html.split('<td').find((td) => td.includes(`data-label="${label}"`)) ?? ''

const described = (html: string): string => /aria-description="([^"]*)"/.exec(html)?.[1] ?? ''

const text = (html: string): string =>
  html
    .slice(html.indexOf('>') + 1)
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()

describe('a repository in the list', () => {
  it('links the whole row to the repository and never uses a native title', () => {
    const html = row(busy)
    expect(html).toContain('class="route-link clip rl-repo row-link"')
    expect(html).not.toContain('title="')
  })

  it('says its health with the reason in words', () => {
    expect(text(cell(row(busy), 'Health'))).toBe('Failing ci broke 2 h ago, 2 red runs')
  })

  it('keeps what is running apart from the number of runs', () => {
    const html = row(busy)
    expect(text(cell(html, 'Runs'))).toBe('42')
    expect(text(cell(html, 'By day'))).toBe('1 running, 2 queued')
  })

  it('names the workflow of the duration and how much slower it got', () => {
    const html = cell(row(busy), 'Duration')
    expect(text(html)).toBe('9m 10s ci +20%')
    expect(described(html)).toMatch(/^Median of 6 runs of ci.* newer half 10m 00s, was 8m 20s$/)
    expect(html).toContain('is-slower')
  })

  it('leaves out a change that is noise', () => {
    const steady = { ...history, main: { ...history.main, after_s: 510 } }
    expect(text(cell(row({ ...busy, history: steady }), 'Duration'))).toBe('9m 10s ci')
  })

  it('shows a title from a commit as text', () => {
    expect(row(busy)).toContain('Fix &lt;b&gt;it&lt;/b&gt;')
  })
})

describe('a repository without runs', () => {
  it('says that it never had one', () => {
    expect(text(cell(row(blank), 'Last run'))).toBe('No runs yet')
    expect(text(cell(row(blank), 'Health'))).toBe('Not enough data No run in this range')
  })

  it('says that it is being read, or that GitHub refused it', () => {
    expect(row({ ...blank, unread: 'pending' })).toContain('Reading')
    expect(row({ ...blank, unread: 'refused' })).toContain('Not read')
    expect(row({ ...blank, unread: 'pending' })).not.toContain('No runs yet')
  })

  it('shows no zero that nobody counted', () => {
    const html = row({ ...blank, runs: 0, unread: 'refused' })
    expect(html).not.toMatch(/>0</)
    expect(html).not.toContain('open PR')
  })
})
