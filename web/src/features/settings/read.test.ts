import { describe, expect, it } from 'vite-plus/test'
import { formatValue, readFeatures, readPanelRows, readRepos, readThresholds } from './read'

describe('formatValue', () => {
  it.each([
    [1.25, '1.25'],
    [true, 'true'],
    ['x', 'x'],
    [{ linux: 0.008, macos: 0.08 }, 'linux 0.008, macos 0.08'],
    [[1, 2], '1, 2'],
    [null, '–'],
  ])('formats %j as %s', (input, want) => {
    expect(formatValue(input)).toBe(want)
  })
})

describe('readThresholds', () => {
  it.each([
    ['null when absent', {}, null],
    ['null when not an object', { thresholds: [1] }, null],
    ['empty object', { thresholds: {} }, []],
  ])('%s', (_name, config, want) => {
    expect(readThresholds(config)).toEqual(want)
  })

  it('orders known keys first and keeps unknown ones', () => {
    const rows = readThresholds({ thresholds: { zeta: 1, history_runs: 10, shard_ratio: 1.25, alpha: 2 } })
    expect(rows?.map((r) => r.key)).toEqual(['shard_ratio', 'history_runs', 'alpha', 'zeta'])
    expect(rows?.[0]?.meaning).not.toBe('')
    expect(rows?.[2]?.meaning).toBe('')
  })
})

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

describe('readFeatures and readRepos', () => {
  it('reads sorted flags', () => {
    expect(readFeatures({ features: { prs: true, logs: false } })).toEqual([
      { name: 'logs', enabled: false },
      { name: 'prs', enabled: true },
    ])
    expect(readFeatures({})).toBeNull()
  })

  it('keeps only string repositories', () => {
    expect(readRepos({ repos: ['a/b', 3] })).toEqual(['a/b'])
    expect(readRepos({})).toBeNull()
  })
})
