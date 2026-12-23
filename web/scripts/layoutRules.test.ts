import { describe, expect, it } from 'vite-plus/test'
import { judge, scan, type Allow } from './layoutRules.ts'

const rulesOf = (css: string): string[] => scan('a.css', css).map((f) => f.rule)

describe('scan', () => {
  it('flags overflow hidden next to a fixed block size', () => {
    expect(rulesOf('.a { overflow: hidden; block-size: 4rem; }')).toEqual(['clip-fixed-size'])
    expect(rulesOf('.a { overflow-y: clip; height: 40px; }')).toEqual(['clip-fixed-size'])
  })

  it('lets a box that sizes to its content clip', () => {
    expect(rulesOf('.a { overflow: hidden; block-size: auto; }')).toEqual([])
    expect(rulesOf('.a { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }')).toEqual([])
    expect(rulesOf('.a { overflow-x: clip; block-size: 100%; }')).toEqual([])
  })

  it('flags a box sized to the screen', () => {
    expect(rulesOf('.a { block-size: 100dvh; }')).toEqual(['viewport-unit'])
    expect(rulesOf('.a { max-block-size: calc(100vh - 2rem); }')).toEqual(['viewport-unit'])
    expect(rulesOf('.a { inset-block: 12dvh auto; }')).toEqual([])
  })

  it('flags a zero minimum size', () => {
    expect(rulesOf('.a { min-block-size: 0; }')).toEqual(['min-height-zero'])
    expect(rulesOf('.a { min-height: 0; }')).toEqual(['min-height-zero'])
    expect(rulesOf('.a { min-block-size: 9rem; }')).toEqual([])
  })

  it('flags a negative margin in every spelling', () => {
    expect(rulesOf('.a { margin-inline: -4px; }')).toEqual(['negative-margin'])
    expect(rulesOf('.a { margin: calc(var(--pad) * -1); }')).toEqual(['negative-margin'])
    expect(rulesOf('.a { margin-block-start: var(--space-2); }')).toEqual([])
  })

  it('flags size containment and a row with a zero minimum', () => {
    expect(rulesOf('.a { contain: size; }')).toEqual(['contain-size'])
    expect(rulesOf('.a { contain: strict; }')).toEqual(['contain-size'])
    expect(rulesOf('.a { contain: layout; }')).toEqual([])
    expect(rulesOf('.a { grid-template-rows: auto minmax(0, 1fr); }')).toEqual(['row-squeeze'])
    expect(rulesOf('.a { grid-template-rows: auto minmax(min-content, 1fr); }')).toEqual([])
  })

  it('flags a card grid whose last row keeps empty tracks', () => {
    expect(
      rulesOf('.a { grid-template-columns: repeat(auto-fill, minmax(min(100%, 22rem), 1fr)); }'),
    ).toEqual(['ragged-grid'])
    expect(rulesOf('.a { grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr)); }')).toEqual([
      'ragged-grid',
    ])
    expect(rulesOf('.a { grid-template-columns: repeat(auto-fit, minmax(min(26rem, 100%), 1fr)); }')).toEqual(
      ['ragged-grid'],
    )
  })

  it('lets a row of small facts pack into a grid and a fixed column count stand', () => {
    expect(rulesOf('.a { grid-template-columns: repeat(auto-fit, minmax(7.5rem, 1fr)); }')).toEqual([])
    expect(rulesOf('.a { grid-template-columns: repeat(auto-fill, minmax(112px, 1fr)); }')).toEqual([])
    expect(rulesOf('.a { grid-template-columns: repeat(3, minmax(0, 1fr)); }')).toEqual([])
    expect(rulesOf('.a { grid-template-columns: minmax(0, 1fr) minmax(18rem, 22rem); }')).toEqual([])
  })

  it('flags a panel that can grow without limit', () => {
    expect(rulesOf('.cell { max-block-size: none; }')).toEqual(['unbounded-panel'])
    expect(rulesOf('.x > .cell-body { max-height: unset; }')).toEqual(['unbounded-panel'])
    expect(rulesOf('.cell-body-list { overflow-y: visible; }')).toEqual(['unbounded-panel'])
    expect(rulesOf('.cell-body { overflow: hidden visible; }')).toEqual(['unbounded-panel'])
    expect(rulesOf('.cell { min-block-size: 40rem; }')).toEqual(['unbounded-panel'])
    expect(rulesOf('.cell-body { block-size: 640px; }')).toEqual(['unbounded-panel'])
  })

  it('lets a panel be bounded in any way that is a size', () => {
    expect(rulesOf('.cell { max-block-size: 24rem; }')).toEqual([])
    expect(rulesOf('.cell { max-block-size: var(--logs-card-max); }')).toEqual([])
    expect(rulesOf('.cell-body { min-block-size: 32rem; overflow-y: auto; }')).toEqual([])
    expect(rulesOf('.cell { overflow: visible; }')).toEqual([])
  })

  it('reads the subject of a selector, and lets a maximised panel fill the page', () => {
    expect(rulesOf('.page .cell[data-large] > .cell-body { max-block-size: none; }')).toEqual([])
    expect(rulesOf('.cell:hover .panel-menu-btn { max-block-size: none; }')).toEqual([])
    expect(rulesOf('.cell-head, .cell-body { max-block-size: none; }')).toEqual(['unbounded-panel'])
    expect(rulesOf(".cell[data-panel-size='flow'] > .cell-body { max-block-size: none; }")).toEqual([
      'unbounded-panel',
    ])
    expect(rulesOf('.cellar { max-block-size: none; }')).toEqual([])
  })

  it('flags a box that is looked through for a rule about everything in it', () => {
    expect(rulesOf('.page:has(.cell[data-large]) :not(.cell, .cell *) { display: none; }')).toEqual([
      'has-over-all',
    ])
    expect(rulesOf('.a:has(> .b) > * { color: red; }')).toEqual(['has-over-all'])
    expect(rulesOf('.c, .a:has(.b) :first-child { color: red; }')).toEqual(['has-over-all'])
  })

  it('lets a box be looked through for itself or for a part that has a name', () => {
    expect(rulesOf('.a:has(> .b) { color: red; }')).toEqual([])
    expect(rulesOf('.a :has(> .b) { color: red; }')).toEqual([])
    expect(rulesOf('.a:has(> .b) > .c:not(.d) { color: red; }')).toEqual([])
    expect(rulesOf('.a:has(> .b) :is(a, .c) { color: red; }')).toEqual([])
    expect(rulesOf(".a:has(> .b) [role='img'] { color: red; }")).toEqual([])
    expect(rulesOf('.page[data-holds-large] :not(.cell) { display: none; }')).toEqual([])
  })

  it('reads rules nested in at-rules and ignores comments and strings', () => {
    const css = [
      '@media (min-height: 34rem) {',
      '  @container main (min-width: 59rem) {',
      '    .page.fit { min-block-size: 0; }',
      '  }',
      '}',
      '/* .gone { min-block-size: 0; } */',
      ".b::after { content: 'a;b{'; }",
    ].join('\n')
    const found = scan('a.css', css)
    expect(found.map((f) => [f.rule, f.selector, f.line])).toEqual([['min-height-zero', '.page.fit', 3]])
  })
})

describe('judge', () => {
  const finding = scan('a.css', '.a { min-block-size: 0; }')
  const allow = (over: Partial<Allow> = {}): Allow => ({
    file: 'a.css',
    rule: 'min-height-zero',
    selector: '.a',
    reason: 'The scroller of a drawer exactly as tall as the screen.',
    ...over,
  })

  it('passes a finding that has an entry with a reason', () => {
    const v = judge(finding, [allow()])
    expect(v.violations).toEqual([])
    expect(v.allowed).toHaveLength(1)
  })

  it('fails a finding with no entry', () => {
    expect(judge(finding, []).violations).toHaveLength(1)
  })

  it('rejects an entry without a real reason and an entry that matches nothing', () => {
    expect(judge(finding, [allow({ reason: 'ok' })]).invalid).toHaveLength(1)
    expect(judge([], [allow()]).stale).toHaveLength(1)
  })
})
