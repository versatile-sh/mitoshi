import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import type { RepoCardData } from '../overview/types'
import { SomeNames } from './SomeNames'

const named = (repo: string): RepoCardData => ({
  repo,
  provider: 'github',
  default_branch: 'main',
  health: 'ok',
  running: 0,
  queued: 0,
  failed_24h: 0,
  success_rate_7d: null,
  p50_duration_s: null,
  p50_trend_pct: null,
  open_prs: 0,
  sparkline: [],
})

const drawn = (...names: string[]): string =>
  renderToStaticMarkup(<SomeNames cards={names.map((n) => named(`a/${n}`))} />)

const text = (html: string): string => html.replace(/<[^>]+>/g, '')

describe('the names under a figure', () => {
  it('read as a sentence with the number of the others', () => {
    expect(text(drawn('vtc'))).toBe('vtc')
    expect(text(drawn('vtc', 'web-shop'))).toBe('vtc and web-shop')
    expect(text(drawn('vtc', 'web-shop', 'vxc'))).toBe('vtc, web-shop and 1 more')
  })

  it('are never broken at the end of a line', () => {
    expect(drawn('vtc', 'web-shop')).toContain('<span class="rl-whole">web-shop</span>')
  })
})
