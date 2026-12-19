import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import type { RepoTab } from '../../app/route'
import type { RepoCardData } from '../overview/types'
import { RepoHeader } from './RepoHeader'

const card: RepoCardData = {
  repo: 'acme/web',
  provider: 'github',
  default_branch: 'main',
  health: 'ok',
  running: 0,
  queued: 0,
  failed_24h: 0,
  success_rate_7d: 1,
  p50_duration_s: 60,
  p50_trend_pct: null,
  open_prs: 4,
  sparkline: [],
}

vi.mock('../../app/config', () => ({ useConfig: () => ({ mode: 'server', repos: ['acme/web'] }) }))
vi.mock('../../app/compare', () => ({ useCompare: () => false, setCompare: () => {} }))
vi.mock('../overview/api', () => ({ useOverviewData: () => ({ repos: [card], at: '' }) }))
vi.mock('../../shell/VariablesBar', () => ({
  readsVariables: () => false,
  repoVariableKeys: [],
  VariablesBar: () => null,
}))

const render = (tab: RepoTab): string => renderToStaticMarkup(<RepoHeader repo="acme/web" tab={tab} />)

describe('RepoHeader open pull requests', () => {
  it('links the count to the pull requests tab from every other tab', () => {
    expect(render('runs')).toContain('<a href="#/r/acme/web/prs" class="route-link">4 open pull requests</a>')
    expect(render('overview')).toContain('href="#/r/acme/web/prs"')
  })

  it('is plain text on the pull requests tab, because a link there would open the tab already open', () => {
    const out = render('prs')
    expect(out).toContain('<span>4 open pull requests</span>')
    expect(out).not.toContain('href="#/r/acme/web/prs"')
  })
})
