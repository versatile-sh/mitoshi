import { describe, expect, it } from 'vite-plus/test'
import motion from './motion.css?raw'

const rules = (css: string): { selector: string; body: string }[] =>
  [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((m) => ({
    selector: (m[1] ?? '').trim(),
    body: m[2] ?? '',
  }))

const crossfade = rules(motion).filter((r) => r.selector.includes('[data-vt]'))

describe('the page entry animation during a cross-fade', () => {
  it('has rules for the page and the tab panel', () => {
    const selectors = crossfade.map((r) => r.selector).join(' ')
    expect(selectors).toContain('.shell-content > main')
    expect(selectors).toContain("[role='tabpanel']")
  })

  it('never turns the animation off, so ending the cross-fade cannot start it again', () => {
    for (const r of crossfade) expect(r.body).not.toMatch(/animation(-name)?\s*:\s*none/)
  })

  it('only shortens it', () => {
    const entry = crossfade.filter((r) => r.selector.includes('> main'))
    expect(entry.length).toBeGreaterThan(0)
    for (const r of entry) expect(r.body).toMatch(/animation-duration\s*:\s*0s/)
  })
})
