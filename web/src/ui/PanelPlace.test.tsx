import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { Cell } from './Cell'
import { PanelPlaceProvider, type PanelPlace } from './PanelPlace'
import { Stat } from './Stat'

vi.stubGlobal('location', { pathname: '/', search: '' })

const onBoard = (place: Partial<PanelPlace>): string =>
  renderToStaticMarkup(
    <PanelPlaceProvider value={{ id: 'pane-a', actions: [], ...place }}>
      <Stat id="tile-wait" title="Wait" info="How long runs wait." value="4s" />
      <Stat id="tile-cost" title="Cost" info="What runs cost." value="$3" />
      <Cell id="home-runs" title="Runs" size="s">
        rows
      </Cell>
    </PanelPlaceProvider>,
  )

describe('a panel on a board', () => {
  it('is alone where its code draws several', () => {
    const html = onBoard({ only: 'tile-cost' })
    expect(html).toContain('Cost')
    expect(html).not.toContain('Wait')
    expect(html).not.toContain('Runs')
  })

  it('goes by the name of its place, so the same panel can be there twice', () => {
    const html = onBoard({ only: 'home-runs' })
    expect(html).toContain('id="pane-a"')
    expect(html).not.toContain('home-runs')
  })

  it('fills its place, whatever size it has on its page', () => {
    expect(onBoard({ only: 'home-runs' })).toContain('data-panel-size="fill"')
  })

  it('names the repository it is held to', () => {
    expect(onBoard({ only: 'home-runs', about: 'acme/web' })).toContain('panel-about')
    expect(onBoard({ only: 'home-runs' })).not.toContain('panel-about')
  })

  it('is a picture of itself in a bare place: no head, no name to point at, nothing to press', () => {
    for (const only of ['tile-cost', 'home-runs']) {
      const html = onBoard({ only, bare: true })
      expect(html).toContain('id="pane-a"')
      expect(html).not.toMatch(/<header|<button|panel-menu|aria-labelledby/)
    }
    expect(onBoard({ only: 'tile-cost', bare: true })).toContain('$')
    expect(onBoard({ only: 'home-runs', bare: true })).toContain('rows')
  })

  it('has a menu even when it has none on its page', () => {
    expect(onBoard({ only: 'tile-wait' })).toContain('panel-menu')
    expect(
      renderToStaticMarkup(<Stat id="tile-wait" title="Wait" info="How long runs wait." value="4s" />),
    ).not.toContain('panel-menu')
  })
})
