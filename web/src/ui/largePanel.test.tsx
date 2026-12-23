import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { openBrowser } from '../app/address.fixture'
import { closeLarge, largeLink, openLarge } from '../lib/panelLink'
import { Cell } from './Cell'
import { restoreOnEscape } from './Restore'
import { actOnSize } from './sdk/SizeItem'
import { markWayTo } from './wayTo'
import parts from './parts.css?raw'

const AT_ITS_SIZE = '/trends?tab=time&range=7d'
const LARGE = '/trends?tab=time&viewPanel=trend-time&range=7d'

let browser: ReturnType<typeof openBrowser>

beforeEach(() => {
  browser = openBrowser(AT_ITS_SIZE)
  vi.stubGlobal('document', { querySelector: () => null })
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
    expect(browser.bar()).toBe(LARGE)
    closeLarge()
    expect(browser.bar()).toBe(AT_ITS_SIZE)
    expect(largeLink('trend-time')).toBe(`https://ci.example${LARGE}`)
  })

  it('goes back on Escape, unless something else took the key', () => {
    openLarge('trend-time')
    restoreOnEscape(key('Enter'))
    restoreOnEscape(key('Escape', true))
    expect(browser.bar()).toBe(LARGE)
    const pressed = key('Escape')
    restoreOnEscape(pressed)
    expect(browser.bar()).toBe(AT_ITS_SIZE)
    expect(pressed.stopPropagation).toHaveBeenCalledOnce()
  })

  it('stays while a dialog over it is open', () => {
    openLarge('trend-time')
    vi.stubGlobal('document', { querySelector: () => ({}) })
    restoreOnEscape(key('Escape'))
    expect(browser.bar()).toBe(LARGE)
  })

  it('is opened and closed by one item of its menu', () => {
    expect(actOnSize('trend-time', false, 'link')).toBe(false)
    expect(actOnSize('trend-time', false, 'size')).toBe(true)
    expect(browser.bar()).toBe(LARGE)
    actOnSize('trend-time', true, 'size')
    expect(browser.bar()).toBe(AT_ITS_SIZE)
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

  it('marks the boxes around it while it is large, so that nothing has to look for it', () => {
    const marked = new Set<string>()
    const box = (name: string, parentElement: Element | null = null): Element =>
      Object.assign(Object.create(null), {
        parentElement,
        setAttribute: (mark: string) => marked.add(`${name} ${mark}`),
        removeAttribute: (mark: string) => marked.delete(`${name} ${mark}`),
      })
    const unmark = markWayTo(box('panel', box('body', box('page'))))
    expect([...marked]).toEqual(['body data-holds-large', 'page data-holds-large'])
    unmark()
    expect(marked.size).toBe(0)
  })

  it('hides everything of the page that does not lead to it, except what only a screen reader reads', () => {
    expect(parts).toMatch(
      /\.page\[data-holds-large\]\s+:not\(\.cell\[data-large\], \.cell\[data-large\] \*, \[data-holds-large\], \.visually-hidden\) \{\s*display: none !important;/,
    )
  })
})
