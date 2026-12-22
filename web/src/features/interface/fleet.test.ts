import { describe, expect, it } from 'vite-plus/test'
import { colorsOf, linesOf, measured, MOST_LINES, newestOf, workflowName } from './fleet'
import { fleetPoint, fleetRepo } from './testData'

const latest = (controls: number, used: number) => {
  const { latest: run } = fleetRepo()
  return run && { ...run, total: { controls, used } }
}

describe('the lines of the interface over time', () => {
  const shop = fleetRepo()
  const bank = fleetRepo({ repo: 'o/bank' })
  const trend = [
    fleetPoint({ day: '2026-12-15', share: 0.25, problems: null }),
    fleetPoint({ day: '2026-12-18', share: 0.5, problems: 2 }),
    fleetPoint({ day: '2026-12-16', repo: 'o/bank', share: null, problems: 4 }),
  ]

  it('have a value on each day with a run and a gap on the others', () => {
    const lines = linesOf({ repos: [shop, bank], trend }, 'use', true, 'UTC')
    expect(lines?.series.map((s) => [s.label, s.values])).toEqual([['o/shop · e2e', [25, null, null, 50]]])
    expect(lines?.axis).toEqual({ from: Date.parse('2026-12-15'), to: Date.parse('2026-12-19') })
  })

  it('start on the day of the reader, and count problems on their own scale', () => {
    const lines = linesOf({ repos: [shop, bank], trend }, 'problems', false, 'America/Sao_Paulo')
    expect(lines?.axis.from).toBe(Date.parse('2026-12-16T03:00:00Z'))
    expect(lines?.series.map((s) => [s.label, s.values])).toEqual([
      ['e2e', [null, null, 2]],
      ['e2e', [4, null, null]],
    ])
  })

  it('are not there without a run or with a day that is no day', () => {
    expect(linesOf({ repos: [shop], trend: [] }, 'use', true, 'UTC')).toBeNull()
    expect(linesOf({ repos: [shop], trend: [fleetPoint({ day: 'soon' })] }, 'use', true, 'UTC')).toBeNull()
  })

  it('offer only what some run measured', () => {
    expect(measured(trend)).toEqual(['use', 'problems'])
    expect(measured([fleetPoint({ share: null })])).toEqual(['problems'])
    expect(measured([])).toEqual([])
  })
})

describe('the workflows of the interface', () => {
  it('keep their colour whatever their numbers do', () => {
    const [a, b] = [fleetRepo({ repo: 'o/a' }), fleetRepo({ repo: 'o/b' })]
    const before = colorsOf([a, b])
    const after = colorsOf([{ ...b, latest: latest(900, 1) }, a])
    expect(Object.fromEntries(after)).toEqual(Object.fromEntries(before))
  })

  it('are drawn up to the limit, the ones with the most controls', () => {
    const many = Array.from({ length: MOST_LINES + 3 }, (_, i) =>
      fleetRepo({ repo: `o/r${i}`, latest: latest(i + 1, 0) }),
    )
    const colors = colorsOf(many)
    expect(colors.size).toBe(MOST_LINES)
    expect(colors.has('o/r0 e2e')).toBe(false)
    expect(newestOf(many).filter((r) => r.color === null)).toHaveLength(3)
  })

  it('stand with the smallest share first, and those without a file last', () => {
    const rows = newestOf([
      fleetRepo({ repo: 'o/none', latest: null, first: null }),
      fleetRepo({ repo: 'o/half' }),
      fleetRepo({ repo: 'o/low', latest: latest(10, 1), first: { controls: 10, used: 1 } }),
    ])
    expect(rows.map((r) => [r.repo, r.move?.text ?? null])).toEqual([
      ['o/low', null],
      ['o/half', '10 points'],
      ['o/none', null],
    ])
  })

  it('are called by their repository only where it tells them apart', () => {
    expect(workflowName({ repo: 'o/shop', workflow: 'e2e' }, true)).toBe('o/shop · e2e')
    expect(workflowName({ repo: 'o/shop', workflow: 'e2e' }, false)).toBe('e2e')
    expect(workflowName({ repo: 'o/shop', workflow: '' }, false)).toBe('o/shop')
  })
})
