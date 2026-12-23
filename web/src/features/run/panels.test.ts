import { describe, expect, it } from 'vite-plus/test'
import detail from './detail.css?raw'
import sheet from './detail-sheet.css?raw'
import findings from './findings.css?raw'
import footprint from './Footprint.tsx?raw'
import live from '../livetests/live.css?raw'
import path from './longestPath.css?raw'
import run from './run.css?raw'
import splits from './shards.css?raw'
import timeline from './timeline.css?raw'
import shell from '../../shell/shell.css?raw'
import kit from '../../ui/kit.css?raw'
import parts from '../../ui/parts.css?raw'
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
    expect(shell).toMatch(/> \.head-bar\) > \.crumbs \{\s*flex: 99 0 12rem;/)
    expect(parts).toMatch(/\.head-facts > \* \{\s*flex: none;/)
    expect(run).toMatch(/\.head-facts > :is\(\.run-fact, \.run-branch\) \{\s*flex: 0 1 auto;/)
  })

  it('keeps the view switch of a tab off the edge of the window', () => {
    expect(kit).toMatch(/\.section-tools \{[^}]*padding: [^;]*var\(--gutter-page\);/)
  })

  it('narrows the four views of a job where the panel is narrow, before the kit folds them into a picker', () => {
    expect(detail).toMatch(/@container job \(inline-size < 46rem\) \{[^@]*--seg-w: 4\.5rem;/)
    expect(sheet).toMatch(/@container drawer \(width < 28rem\) \{[^@]*--seg-w: 4\.5rem;/)
  })

  it('draws the footprint chart at a fixed height, never a ratio of its width', () => {
    expect(footprint).toContain('const H = 200')
  })

  it('lets no row reach under the scroll bar of its panel, where it would be cut', () => {
    for (const css of [detail, findings, run]) {
      const reaching = css.match(/margin(?:-inline)?: [^;]*\* -1\)[^;]*;/g) ?? []
      expect(reaching.length).toBeGreaterThan(0)
      for (const rule of reaching)
        expect(rule).toContain('min(var(--space-2), var(--pad-end, var(--space-2)))')
    }
  })

  it('keeps the head of a list at the very top of its panel while the list scrolls under it', () => {
    expect(parts).toMatch(/\.cell-body \{\s*--dt-sticky-top: calc\(var\(--pad-card\) \* -1\);/)
    expect(run).toMatch(
      /:has\(> :is\(\.jobs, \.brief, \.path, \.splits\)\) \{\s*--dt-sticky-top: 0px;\s*padding-block: 0;/,
    )
    for (const css of [run, path, splits])
      expect(css).toMatch(/-head \{\s*position: sticky;\s*inset-block-start: var\(--dt-sticky-top, 0px\);/)
  })

  it('lays the head of a list over the icons of its rows, which stand above the link that covers a row', () => {
    expect(parts).toMatch(/:where\(\[data-tip\][^{]*\{\s*position: relative;\s*z-index: var\(--z-float\);/)
    for (const css of [path, splits])
      expect(css).toMatch(/-head \{\s*position: sticky;[^}]*z-index: var\(--z-lift\);/)
  })

  it('draws the limit in the legend of the chart as a line without a height, as the picture for a file expects', () => {
    expect(run).toMatch(/\.swatch\.swatch-limit \{[^}]*\n {2}block-size: 0;/)
  })

  it('has no scroller left on a list the kit body already scrolls', () => {
    expect(run).not.toContain('.jobs-scroll')
    expect(run).not.toContain('.shard-scroll')
    expect(detail).not.toMatch(/\.cell-body[^{]*\{[^}]*overflow(?:-[a-z]+)?:\s*(?:auto|scroll)/)
    expect(live).not.toMatch(/\.lt-(?:list|running|finished)\s*\{[^}]*(?:overflow|max-block-size)/)
  })
})
