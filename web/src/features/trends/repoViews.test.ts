import { describe, expect, it } from 'vite-plus/test'
import { trendsViews, viewOfPanel } from './repoViews'

describe('viewOfPanel', () => {
  it('opens the view that holds the linked panel', () => {
    expect(viewOfPanel('trends-jobs')).toBe('jobs')
    expect(viewOfPanel('trends-runners')).toBe('runners')
    expect(viewOfPanel('trends-waste')).toBe('health')
    expect(viewOfPanel('queue-labels')).toBe('queue')
    expect(viewOfPanel('x-security/findings')).toBe('extensions')
  })

  it('opens the charts for a chart, for a panel it does not know and without a link', () => {
    expect(viewOfPanel('trends-duration')).toBe('charts')
    expect(viewOfPanel('repo-recent')).toBe('charts')
    expect(viewOfPanel(null)).toBe('charts')
  })
})

describe('trendsViews', () => {
  it('offers the extensions only while one of them adds a panel', () => {
    expect(trendsViews(false).map((v) => v.value)).not.toContain('extensions')
    expect(trendsViews(true).map((v) => v.value)).toContain('extensions')
  })
})
