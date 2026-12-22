import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { HeadBar, HeadState } from './HeadBar'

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

  it('shows how far a run that is still going has come', () => {
    expect(render({ progress: { value: 40, label: '4 of 10 jobs done' } })).toMatch(
      /role="progressbar"[^>]*aria-label="4 of 10 jobs done"/,
    )
  })
})

describe('HeadState', () => {
  it('has the colour of the state', () => {
    expect(renderToStaticMarkup(<HeadState tone="danger">Failing</HeadState>)).toBe(
      '<span class="head-state tone-danger">Failing</span>',
    )
  })
})
