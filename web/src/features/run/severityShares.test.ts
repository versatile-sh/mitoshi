import { describe, expect, it } from 'vite-plus/test'
import { severityShares } from './Insights'
import { finding } from './testViews'

describe('severityShares', () => {
  it('counts the findings of each severity, most severe first', () => {
    const out = severityShares([
      finding({ id: 'a', severity: 'critical' }),
      finding({ id: 'b', severity: 'critical' }),
      finding({ id: 'c', severity: 'low' }),
    ])
    expect(out.map((s) => [s.key, s.value])).toEqual([
      ['critical', 2],
      ['high', 0],
      ['medium', 0],
      ['low', 1],
      ['info', 0],
    ])
  })
})
