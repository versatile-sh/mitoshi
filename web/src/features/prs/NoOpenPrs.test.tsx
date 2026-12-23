import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { gapOf } from '../fleet/budget'
import type { RepoSync } from '../../model/types'
import { NoOpenPrs } from './NoOpenPrs'

const sync = (over: Partial<RepoSync>): RepoSync => ({
  repo: 'o/r',
  synced_at: null,
  syncing: false,
  stored: 0,
  ...over,
})

describe('NoOpenPrs', () => {
  it('does not claim there are no pull requests while fetching is held and nothing was fetched', () => {
    const html = renderToStaticMarkup(
      <NoOpenPrs gap={gapOf([sync({ stale: 'budget', paused_until: '2026-12-19T22:30:00Z' })])} />,
    )
    expect(html).toContain('Not fetched yet')
    expect(html).toMatch(/paused by the GitHub budget until \d\d:\d\d/)
    expect(html).not.toContain('No open pull requests')
  })

  it('says there are none once the repositories were fetched', () => {
    const html = renderToStaticMarkup(
      <NoOpenPrs gap={gapOf([sync({ synced_at: '2026-12-19T20:00:00Z' })])} />,
    )
    expect(html).toContain('No open pull requests')
  })
})
