import { describe, expect, it } from 'vite-plus/test'
import { readFeatures, readPanelRows } from './read'

describe('readPanelRows', () => {
  it('returns null without dashboard panels', () => {
    expect(readPanelRows({ dashboard: {} })).toBeNull()
  })

  it('reads target from repo or metric and tolerates junk', () => {
    const rows = readPanelRows({
      dashboard: {
        panels: [{ id: 'a', type: 'stat', metric: 'running', span: 3 }, { type: 'runs', repo: 'o/r' }, 7],
      },
    })
    expect(rows).toEqual([
      { id: 'a', type: 'stat', span: '3', target: 'running' },
      { id: 'panel-2', type: 'runs', span: '–', target: 'o/r' },
    ])
  })
})

describe('readFeatures', () => {
  it('reads sorted flags', () => {
    expect(readFeatures({ features: { prs: true, logs: false } })).toEqual([
      { name: 'logs', enabled: false },
      { name: 'prs', enabled: true },
    ])
    expect(readFeatures({})).toBeNull()
  })
})
