import { describe, expect, it } from 'vite-plus/test'
import detail from './detail.css?raw'
import footprint from './Footprint.tsx?raw'
import live from '../livetests/live.css?raw'
import run from './run.css?raw'
import timeline from './timeline.css?raw'
import shell from '../../shell/shell.css?raw'
import kit from '../../ui/kit.css?raw'
import workflow from './workflow.css?raw'

describe('run panel css', () => {
  it('has no viewport unit: the frame of the tab gives each panel what is left of the screen', () => {
    for (const css of [detail, run, timeline, workflow]) expect(css).not.toMatch(/\d(?:vh|dvh)\b/)
  })

  it('puts the two panels of a tab side by side in its frame', () => {
    expect(run).toMatch(
      /:is\(\.pane-failures, \.pane-insights, \.pane-jobs\):has\(> :nth-child\(2\)\) \{\s*--frame-cols: /,
    )
    expect(run).toMatch(/\.pane-summary > \.panel-frame\.has-top \{\s*--frame-cols: /)
    expect(detail).toMatch(/\.pane-graph\.has-detail \{\s*--frame-cols: /)
  })

  it('lets the title of a run give way first, then its branch, and never the commit', () => {
    expect(shell).toMatch(/\.crumbs \{\s*flex: 0 1 auto;/)
    expect(shell).toMatch(/\.topbar-page \{\s*display: flex;\s*flex: 1 0 auto;/)
    expect(run).toMatch(/\.run-facts > \* \{\s*flex: none;/)
    expect(run).toMatch(/\.run-facts > :is\(\.run-fact, \.run-branch\) \{\s*flex: 0 1 auto;/)
  })

  it('keeps the view switch of a tab off the edge of the window', () => {
    expect(kit).toMatch(
      /\.section-tabs:has\(> \.segmented-host[^{]*\{\s*padding-inline-end: var\(--gutter-page\)/,
    )
  })

  it('draws the footprint chart at a fixed height, never a ratio of its width', () => {
    expect(footprint).toContain('const H = 200')
  })

  it('has no scroller left on a list the kit body already scrolls', () => {
    expect(run).not.toContain('.jobs-scroll')
    expect(run).not.toContain('.shard-scroll')
    expect(detail).not.toMatch(/\.cell-body[^{]*\{[^}]*overflow(?:-[a-z]+)?:\s*(?:auto|scroll)/)
    expect(live).not.toMatch(/\.lt-(?:list|running|finished)\s*\{[^}]*(?:overflow|max-block-size)/)
  })
})
