import { describe, expect, it } from 'vite-plus/test'
import detail from './detail.css?raw'
import footprint from './Footprint.tsx?raw'
import live from '../livetests/live.css?raw'
import run from './run.css?raw'
import timeline from './timeline.css?raw'

describe('run panel css', () => {
  it('has no viewport unit on a panel: the kit caps every body', () => {
    expect(detail).not.toMatch(/\bvh\b|dvh/)
    expect(timeline).not.toMatch(/\bvh\b|dvh/)
  })

  it('ties only the log viewer and the run page height caps to the screen', () => {
    const rules = [...run.matchAll(/([^{}]+)\{[^}]*\b100dvh\b[^}]*\}/g)].map((m) => (m[1] ?? '').trim())
    expect(rules).toEqual(['.page.run-page', '.pane-jobs .log-scroll,\n.pane-failures .log-scroll'])
  })

  it('never lets a screen-tied cap fall below its row floor', () => {
    expect(run).toMatch(/--run-tl-max: max\(calc\(var\(--control-height\) \* \(var\(--run-tl-rows\) \+ 1\)\), /)
    expect(run).toMatch(/--run-steps-max: max\(calc\(var\(--control-height\) \* 11\), /)
  })

  it('puts the job list and the open job side by side, freeing them from the full-row span of their cells', () => {
    const rule = /@container run \(min-width: (\d+)rem\) \{\s*\.pane-jobs:has\(> :nth-child\(2\)\) \{[^}]*grid-template-columns:[^}]*\}\s*\.pane-jobs:has\(> :nth-child\(2\)\) > \* \{[^}]*grid-column: auto;/.exec(run)
    expect(rule).not.toBeNull()
    expect(Number(rule?.[1])).toBeLessThanOrEqual(64)
  })

  it('draws the footprint chart at a fixed height, never a ratio of its width', () => {
    expect(footprint).toContain('const H = 200')
  })

  it('has no scroller left on a list the kit body already scrolls', () => {
    expect(run).not.toContain('.jobs-scroll')
    expect(run).not.toContain('.shard-scroll')
    expect(detail).not.toContain('.cell-body')
    expect(live).not.toMatch(/\.lt-(?:list|running|finished)\s*\{[^}]*(?:overflow|max-block-size)/)
  })

  it('gives both cards of the Jobs tab the same screen-tied height and one scroller each', () => {
    expect(run).toContain('--run-jobs-body: calc(var(--run-tl-max) + 7rem);')
    expect(run).toMatch(/\.pane-jobs:has\(> :nth-child\(2\)\) > \.cell,\s*\.pane-jobs:has\(> :nth-child\(2\)\) \.job-pane > \.cell \{[^}]*block-size: calc\(var\(--run-jobs-body\) \+ var\(--run-cell-head\)\);/)
    expect(run).toMatch(/\.pane-jobs:has\(> :nth-child\(2\)\) #job \.steps-box \{[^}]*max-block-size: none;[^}]*overflow-y: visible;/)
  })
})
