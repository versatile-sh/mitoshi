import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { PrInterface } from './PrInterface'
import { base, pullRun } from './testData'
import type { PullRunInterface } from './types'

vi.stubGlobal('location', { pathname: '/', search: '' })

const draw = (...runs: PullRunInterface[]): string =>
  renderToStaticMarkup(<PrInterface repo="o/shop" runs={runs} />).replaceAll('&amp;', '&')

const words = (html: string): string => html.replaceAll(/<[^>]*>/g, ' ').replaceAll(/\s+/g, ' ')

describe('the interface in a pull request', () => {
  it('says first what needs a look, then how the whole stands', () => {
    const out = draw(
      pullRun({
        change: { fresh: 4, untested: 2, lost: 0 },
        accessibility: { fresh: 1, known: 2, unknown: 0, fixed: 0 },
        total: { controls: 10, used: 6 },
      }),
    )
    expect(words(out)).toContain('2 new controls without a test, 1 new accessibility problem')
    expect(words(out)).toContain(
      'e2e · 60% of 10 controls in use, up 10 points, 3 accessibility problems · against run #7',
    )
    expect(out).toContain('href="/run/o/shop/42/1?tab=tests&tool=interface"')
    expect(out).toContain('href="/run/o/shop/42/1?tab=tests&tool=accessibility"')
  })

  it('does not say the same twice when there is nothing to compare with', () => {
    const said = words(draw(pullRun({ change: null, accessibility: null, base: null, no_base: 'no_run' })))
    expect(said).toContain('50% of the controls in use, 3 accessibility problems')
    expect(said).toContain(
      'e2e · 5 of 10 controls in use · The base branch has no earlier run of this workflow.',
    )
    expect(said.match(/accessibility problems/g)).toHaveLength(1)
  })

  it('shows no move of a run that may lack a part, and says so', () => {
    const said = words(draw(pullRun({ total: { controls: 10, used: 9 }, gaps: ['missing_shard'] })))
    expect(said).not.toContain('40 points')
    expect(said).toContain('the run may lack a part')
    expect(
      words(draw(pullRun({ base: base({ partial: true }), total: { controls: 10, used: 9 } }))),
    ).not.toContain('40 points')
  })

  it('leads only to what the run has, and is absent for one without files', () => {
    const out = draw(pullRun({ problems: null, accessibility: null }))
    expect(out).toContain('tool=interface')
    expect(out).not.toContain('tool=accessibility')
    expect(draw(pullRun({ total: null, change: null, problems: null, accessibility: null }))).toBe('')
  })
})
