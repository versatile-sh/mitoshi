import { describe, expect, it } from 'vite-plus/test'
import detail from './detail.css?raw'
import footprint from './Footprint.tsx?raw'
import run from './run.css?raw'
import timeline from './timeline.css?raw'

describe('run panel css', () => {
  it('has no viewport unit on a panel: the kit caps every body', () => {
    expect(detail).not.toMatch(/\bvh\b|dvh/)
    expect(timeline).not.toMatch(/\bvh\b|dvh/)
  })

  it('keeps the screen-tied height to the log viewer, which is a flow panel', () => {
    const rules = [...run.matchAll(/([^{}]+)\{[^}]*\b100dvh\b[^}]*\}/g)].map((m) => (m[1] ?? '').trim())
    expect(rules).toEqual(['.pane-jobs .log-scroll,\n.pane-failures .log-scroll'])
  })

  it('draws the footprint chart at a fixed height, never a ratio of its width', () => {
    expect(footprint).toContain('const H = 200')
  })

  it('has no scroller left on a list the kit body already scrolls', () => {
    expect(run).not.toContain('.jobs-scroll')
    expect(run).not.toContain('.shard-scroll')
    expect(detail).not.toContain('.cell-body')
  })
})
