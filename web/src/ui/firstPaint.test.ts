import { describe, expect, it } from 'vite-plus/test'
import page from '../../index.html?raw'
import base from './base.css?raw'
import tokens from './tokens.css?raw'

const style = page.match(/<style>([\s\S]*?)<\/style>/)?.[1] ?? ''

const block = (css: string, selector: string): string =>
  css.match(new RegExp(`${selector}[^{]*\\{([^}]*)\\}`))?.[1] ?? ''

const named = (css: string): Map<string, string> =>
  new Map([...css.matchAll(/(--[\w-]+):\s*([^;]+);/g)].map((m) => [m[1] ?? '', (m[2] ?? '').trim()]))

const themes = [
  { name: 'light', own: block(style, ':root'), all: tokens.slice(tokens.indexOf("[data-theme='light']")) },
  {
    name: 'dark',
    own: block(style, "\\[data-theme='dark'\\]"),
    all: tokens.slice(tokens.indexOf("[data-theme='dark']")),
  },
]

describe('the first screen', () => {
  it.each(themes)(
    'has the $name colours of the app, so nothing changes when its sheets arrive',
    ({ own, all }) => {
      const mine = named(own)
      const theirs = named(all.slice(0, all.indexOf('}')))
      expect(mine.size).toBe(3)
      for (const [name, value] of mine) expect([name, theirs.get(name)]).toEqual([name, value])
    },
  )

  it('has the sizes of the app', () => {
    const size = named(tokens)
    expect(block(style, '\\.boot-mark')).toContain(`${size.get('--text-splash') ?? ''} / 1`)
    expect(block(style, '\\.boot-mark')).toContain(`letter-spacing: ${size.get('--tracking-display') ?? ''}`)
    expect(block(style, '\\.boot-text')).toContain(
      `${size.get('--text-title') ?? ''} / ${size.get('--leading-body') ?? ''}`,
    )
  })

  it('stands below every other sheet and is written in one place', () => {
    expect(style.trim().startsWith('@layer boot {')).toBe(true)
    expect(base).not.toContain('.boot')
  })

  it('asks for the two fonts it uses before anything else', () => {
    const fonts = [...style.matchAll(/url\('([^']+)'\)/g)].map((m) => m[1] ?? '')
    expect(fonts).toHaveLength(2)
    for (const font of fonts) expect(page).toContain(`<link rel="preload" href="${font}" as="font"`)
  })
})
