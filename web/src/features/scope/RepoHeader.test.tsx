import { renderToStaticMarkup } from 'react-dom/server'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import type { RepoCardData } from '../overview/types'
import { runAt } from '../repos/runAt.fixture'
import { RepoHeader } from './RepoHeader'

const blank: RepoCardData = {
  repo: 'acme/web',
  provider: 'github',
  default_branch: 'main',
  health: 'failing',
  running: 0,
  queued: 0,
  failed_24h: 2,
  success_rate_7d: 0.5,
  p50_duration_s: 60,
  p50_trend_pct: null,
  open_prs: 4,
  sparkline: [],
}

const held = vi.hoisted(() => ({ cards: [] as unknown[] }))

vi.mock('../../app/config', () => ({ useConfig: () => ({ mode: 'server', repos: [], sampler: true }) }))
vi.mock('../overview/api', () => ({ useOverviewData: () => ({ repos: held.cards, at: '' }) }))
vi.mock('../extensions/ExtensionLinks', () => ({ ExtensionLinks: () => null }))

const render = (repo = 'acme/web'): string => renderToStaticMarkup(<RepoHeader repo={repo} />)

describe('RepoHeader', () => {
  beforeEach(() => {
    held.cards = [{ ...blank, last_run: runAt(new Date(Date.now() - 3600_000).toISOString()) }]
  })

  it('names the repository once, for a screen reader, because the path line shows it', () => {
    expect(render().match(/>web</g)).toHaveLength(1)
    expect(render()).toContain('<h1 class="head-name is-short">web</h1>')
  })

  it('says the state in its colour, and leads to the last run and to GitHub', () => {
    const html = render()
    expect(html).toMatch(/head-state tone-danger[^>]*>Failing/)
    expect(html).toMatch(/href="#\/run\/[^>]*>Last run/)
    expect(html).toContain('href="https://github.com/acme/web"')
  })

  it('says that a repository nobody follows is not followed', () => {
    held.cards = []
    expect(render()).toContain('Not followed')
    expect(render()).not.toContain('Last run')
  })

  it('has no way to GitHub for a repository of this machine', () => {
    held.cards = []
    expect(render('local/web')).not.toContain('github.com')
  })
})
