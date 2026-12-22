import { describe, expect, it } from 'vite-plus/test'
import { panelKind, panelText, unread } from './panel'

describe('panelText', () => {
  it.each([
    [null, 'count', '-'],
    [12.345, 'count', '12.35'],
    [12.34, 'percent', '12.3%'],
    [3.5, 'usd', '$3.50'],
    [90, 'seconds', '1m 30s'],
  ])('writes %s %s as %s', (value, unit, text) => {
    expect(panelText(value, unit)).toBe(text)
  })

  it('counts a unit it does not know', () => {
    expect(panelKind('lines')).toBe('count')
  })
})

describe('unread', () => {
  it('is what the server still reads', () => {
    const answer = { unit: 'count', since: '', until: '', rows: [], cols: [], values: [], counted: 0 }
    expect(unread(undefined)).toBe(0)
    expect(unread(answer)).toBe(0)
    expect(unread({ ...answer, coverage: { runs_considered: 9, runs_analysed: 5, runs_failed: 1 } })).toBe(3)
  })
})
