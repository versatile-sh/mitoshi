import { describe, expect, it } from 'vite-plus/test'
import detail from './detail.css?raw'
import footprint from './Footprint.tsx?raw'
import live from '../livetests/live.css?raw'
import run from './run.css?raw'
import timeline from './timeline.css?raw'
import workflow from './workflow.css?raw'

describe('run panel css', () => {
  it('has no viewport unit: the frame of the tab gives each panel what is left of the screen', () => {
    for (const css of [detail, run, timeline, workflow]) expect(css).not.toMatch(/\d(?:vh|dvh)\b/)
  })

  it('puts the two panels of a tab side by side in its frame', () => {
    expect(run).toMatch(/:is\(\.pane-failures, \.pane-jobs\):has\(> :nth-child\(2\)\) \{\s*--frame-cols: /)
    expect(run).toMatch(/\.pane-summary > \.panel-frame\.has-top \{\s*--frame-cols: /)
    expect(detail).toMatch(/\.pane-graph\.has-detail \{\s*--frame-cols: /)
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
})
