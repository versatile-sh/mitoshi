import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import type { BaseDelta } from './baseline'
import type { PullFigure } from './derive'
import { PrStats } from './PrStats'

vi.stubGlobal('location', { pathname: '/', search: '' })

const wall: PullFigure = {
  key: 'wall',
  label: 'Wall time',
  value: '19m 40s',
  sub: 'ci, the longest of 2 runs',
  hint: 'the longest run',
}
const cost: PullFigure = {
  key: 'cost',
  label: 'Billed',
  value: '$3.42',
  sub: '2 runs at list price',
  hint: 'what the runs cost',
}

const delta: BaseDelta = {
  base: 'main',
  head_s: 1180,
  base_s: 1300,
  pct: -9,
  workflows: [{ workflow: 'ci', head_s: 1180, base_s: 1300, pct: -9, samples: 10 }],
  cost: { head: 3.42, base: 3, pct: 14 },
}

const html = (figures: PullFigure[], against: BaseDelta | null = null): string =>
  renderToStaticMarkup(<PrStats figures={figures} delta={against} />)

describe('PrStats', () => {
  it('draws a tile for each figure that is known and none for the others', () => {
    const out = html([wall])
    expect(out).toContain('Wall time')
    expect(out.match(/<section/g)).toHaveLength(1)
    expect(html([])).toBe('')
  })

  it('says under a figure what it was read from', () => {
    expect(html([wall, cost])).toContain('ci, the longest of 2 runs')
    expect(html([wall, cost])).toContain('2 runs at list price')
  })

  it('compares the wall time and the cost with the base branch', () => {
    const out = html([wall, cost], delta)
    expect(out.match(/vs main/g)).toHaveLength(2)
    expect(out).not.toContain('the longest of')
    expect(out).toContain('−9%')
  })
})
