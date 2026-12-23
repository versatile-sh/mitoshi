import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { HeadBar, HeadState } from './HeadBar'
import css from './parts.css?raw'

const render = (over: Partial<Parameters<typeof HeadBar>[0]> = {}): string =>
  renderToStaticMarkup(<HeadBar title="Fix the cache key" facts={<span>main</span>} {...over} />)

describe('HeadBar', () => {
  it('is one row with the facts and the actions, under a heading with the name', () => {
    const html = render({ actions: <button type="button">Rerun</button> })
    expect(html.match(/<h1/g)).toHaveLength(1)
    expect(html).toContain('class="head is-row"')
    expect(html).toMatch(/head-facts.*main.*head-actions.*Rerun/)
  })

  it('has no empty place for actions it was not given', () => {
    expect(render()).not.toContain('head-actions')
  })

  it('keeps a short name in the path line and lets a long one be read whole', () => {
    expect(render({ short: true })).toContain('<h1 class="head-name is-short">')
    expect(render()).toContain('<h1 class="head-name">')
  })

  it('leaves a fact out whole where a short head has no room for it, never half of it behind a button', () => {
    expect(render({ short: true })).toContain('<div class="head-bar is-short"><div class="head-facts">')
    const rule = /\.head-bar\.is-short > \.head-facts \{[^}]*\}/.exec(css)?.[0] ?? ''
    expect(rule).toContain('flex-wrap: wrap;')
    expect(rule).toContain('overflow: clip;')
    expect(rule).toMatch(/max-block-size: var\(--space-5\);/)
  })

  it('shows how far a run that is still going has come', () => {
    expect(render({ progress: { value: 40, label: '4 of 10 jobs done' } })).toMatch(
      /role="progressbar"[^>]*aria-label="4 of 10 jobs done"/,
    )
  })
})

describe('HeadState', () => {
  it('is a tag in the colour of the state', () => {
    expect(renderToStaticMarkup(<HeadState tone="danger">Failing</HeadState>)).toBe(
      '<span class="badge head-state tone-danger">Failing</span>',
    )
  })
})
