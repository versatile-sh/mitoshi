import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { closeLarge, largeLink, openLarge } from '../lib/panelLink'
import { Cell } from './Cell'
import { restoreOnEscape } from './Restore'
import { actOnSize } from './sdk/SizeItem'
import parts from './parts.css?raw'

const at = { origin: 'http://127.0.0.1:7788', pathname: '/', search: '', hash: '' }

beforeEach(() => {
  Object.assign(at, { search: '?range=7d', hash: '#/trends?tab=time' })
  vi.stubGlobal('location', at)
  vi.stubGlobal('document', { querySelector: () => null })
  vi.stubGlobal('history', {
    state: null,
    replaceState: (_state: unknown, _title: string, to: string) => {
      at.search = new URL(to, at.origin).search
    },
  })
})
afterEach(() => vi.unstubAllGlobals())

const key = (name: string, taken = false) => ({
  key: name,
  defaultPrevented: taken,
  preventDefault: vi.fn(),
  stopPropagation: vi.fn(),
})

describe('a maximised panel', () => {
  it('is named by the address, beside what the address already says', () => {
    openLarge('trend-time')
    expect(at.search).toBe('?range=7d&viewPanel=trend-time')
    closeLarge()
    expect(at.search).toBe('?range=7d')
    expect(largeLink('trend-time')).toBe(
      'http://127.0.0.1:7788/?range=7d&viewPanel=trend-time#/trends?tab=time',
    )
  })

  it('goes back on Escape, unless something else took the key', () => {
    openLarge('trend-time')
    restoreOnEscape(key('Enter'))
    restoreOnEscape(key('Escape', true))
    expect(at.search).toContain('viewPanel=trend-time')
    const pressed = key('Escape')
    restoreOnEscape(pressed)
    expect(at.search).toBe('?range=7d')
    expect(pressed.stopPropagation).toHaveBeenCalledOnce()
  })

  it('stays while a dialog over it is open', () => {
    openLarge('trend-time')
    vi.stubGlobal('document', { querySelector: () => ({}) })
    restoreOnEscape(key('Escape'))
    expect(at.search).toContain('viewPanel=trend-time')
  })

  it('is opened and closed by one item of its menu', () => {
    expect(actOnSize('trend-time', false, 'link')).toBe(false)
    expect(actOnSize('trend-time', false, 'size')).toBe(true)
    expect(at.search).toContain('viewPanel=trend-time')
    actOnSize('trend-time', true, 'size')
    expect(at.search).toBe('?range=7d')
  })

  it('leaves a panel at its own size while the address names no panel', () => {
    const html = renderToStaticMarkup(
      <Cell id="trend-time" title="Time" size="m">
        x
      </Cell>,
    )
    expect(html).toContain('data-panel-size="m"')
    expect(html).not.toContain('data-large')
    expect(html).not.toContain('Restore')
  })

  it('hides everything of the page that does not lead to it, except what only a screen reader reads', () => {
    expect(parts).toMatch(
      /\.page:has\(\.cell\[data-large\]\)\s+:not\(\.cell\[data-large\], \.cell\[data-large\] \*, :has\(\.cell\[data-large\]\), \.visually-hidden\) \{\s*display: none !important;/,
    )
  })
})
